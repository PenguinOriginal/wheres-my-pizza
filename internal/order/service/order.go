package service

import (
	"context"
	"fmt"
	"time"

	"wheres-my-pizza/internal/order/model"
	"wheres-my-pizza/pkg/logger"

	"github.com/jackc/pgx/v5"
)

type OrderRepository interface {
	BeginTx(ctx context.Context) (pgx.Tx, error)
	CreateOrder(ctx context.Context, tx pgx.Tx, order *model.Order) (int, error)
	CreateItem(ctx context.Context, tx pgx.Tx, item *model.OrderItem) (int, error)
	CreateLog(ctx context.Context, tx pgx.Tx, logEntry *model.OrderStatusLog) (int, error)
	GetNextOrderSequence(ctx context.Context, tx pgx.Tx, date string) (int, error)
	GetOrders(ctx context.Context, page, limit int) ([]*model.Order, int, error)
	GetOrder(ctx context.Context, orderNumber string) (*model.Order, error)
}

type OrderPublisher interface {
	PublishCreatedOrder(ctx context.Context, order *model.Order) error
}

type OrderService struct {
	repo OrderRepository
	rmq  OrderPublisher
}

func NewOrderService(r OrderRepository, rmq OrderPublisher) *OrderService {
	return &OrderService{repo: r, rmq: rmq}
}

func (s *OrderService) CreateOrder(ctx context.Context, order *model.Order) (*model.Order, error) {
	// Извлекаем или генерируем request_id
	rid := ""
	if v := ctx.Value("request_id"); v != nil {
		if str, ok := v.(string); ok {
			rid = str
		}
	}
	if rid == "" {
		rid = fmt.Sprintf("req-%d", time.Now().UnixNano())
	}

	if err := order.Validate(); err != nil {
		if vErr, ok := err.(*model.ValidationError); ok {
			logger.Log(logger.ERROR, "order-service", "validation_failed", "order validation failed", rid,
				map[string]interface{}{"error": vErr.Details}, err)

			return nil, vErr
		}

		logger.Log(logger.ERROR, "order-service", "validation_failed", "unexpected error during validation", rid,
			map[string]interface{}{"error": err.Error()}, err)
		return nil, fmt.Errorf("unexpected validation error: %w", err)
	}

	var total float64
	for _, item := range order.Items {
		total += item.Price * float64(item.Quantity) // Считаем общую сумму заказа
	}
	order.TotalAmount = total

	// Определяем приоритет заказа на основе общей суммы
	switch {
	case total > 100:
		order.Priority = 10
	case total >= 50:
		order.Priority = 5
	default:
		order.Priority = 1
	}

	// Начинаем транзакцию
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		logger.Log(logger.ERROR, "order-service", "db_transaction_failed", "failed to begin transaction", rid,
			map[string]interface{}{"error": err.Error()}, err)
		return nil, err
	}

	// Функция для отката транзакции в случае ошибки
	rollback := func() {
		if err := tx.Rollback(ctx); err != nil && err != pgx.ErrTxClosed {
			logger.Log(logger.ERROR, "order-service", "db_rollback_failed", "failed to rollback transaction", rid,
				map[string]interface{}{"error": err.Error()}, err)
		}
	}

	// Генерируем уникальный номер заказа в формате ORD_YYYYMMDD_XXX
	today := time.Now().UTC().Format("20060102")
	seq, err := s.repo.GetNextOrderSequence(ctx, tx, today)
	if err != nil {
		rollback() // Откатываем транзакцию при ошибке
		logger.Log(logger.ERROR, "order-service", "sequence_fetch_failed", "failed to get next order sequence", rid,
			map[string]interface{}{"error": err.Error()}, err)
		return nil, fmt.Errorf("failed to get next order sequence: %w", err)
	}

	orderNumber := fmt.Sprintf("ORD_%s_%03d", today, seq)
	order.Number = orderNumber
	order.Status = model.StatusReceived
	order.CreatedAt = time.Now()
	order.UpdatedAt = time.Now()

	orderID, err := s.repo.CreateOrder(ctx, tx, order)
	if err != nil {
		rollback()
		logger.Log(logger.ERROR, "order-service", "db_insert_failed", "failed to insert order", rid,
			map[string]interface{}{"order_number": order.Number, "error": err.Error()}, err)
		return nil, err
	}
	order.ID = orderID

	for i := range order.Items {
		order.Items[i].OrderID = orderID
		order.Items[i].CreatedAt = time.Now()
		itemID, err := s.repo.CreateItem(ctx, tx, &order.Items[i])
		if err != nil {
			rollback()
			logger.Log(logger.ERROR, "order-service", "db_insert_failed", "failed to insert order item", rid,
				map[string]interface{}{"order_number": order.Number, "item_name": order.Items[i].Name, "error": err.Error()}, err)
			return nil, err
		}
		order.Items[i].ID = itemID
	}

	logEntry := &model.OrderStatusLog{
		OrderID:   orderID,
		Status:    model.StatusReceived,
		ChangedBy: "system",
		ChangedAt: time.Now(),
		Notes:     nil,
	}
	logID, err := s.repo.CreateLog(ctx, tx, logEntry)
	if err != nil {
		rollback()
		logger.Log(logger.ERROR, "order-service", "db_insert_failed", "failed to insert order status log", rid,
			map[string]interface{}{"order_number": order.Number, "error": err.Error()}, err)
		return nil, err
	}
	logEntry.ID = logID

	// Публикуем сообщение о новом заказе в RabbitMQ
	if err := s.rmq.PublishCreatedOrder(ctx, order); err != nil {
		rollback()
		logger.Log(logger.ERROR, "order-service", "rabbitmq_publish_failed", "failed to publish order", rid,
			map[string]interface{}{"order_number": order.Number, "priority": order.Priority}, err)
		return nil, fmt.Errorf("failed to publish order: %w", err)
	}
	// Фиксируем транзакцию
	if err := tx.Commit(ctx); err != nil {
		rollback()
		logger.Log(logger.ERROR, "order-service", "db_transaction_failed", "failed to commit transaction", rid,
			map[string]interface{}{"order_number": order.Number, "error": err.Error()}, err)
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	logger.Log(logger.DEBUG, "order-service", "order_published", "order published to RabbitMQ", rid,
		map[string]interface{}{"order_number": order.Number, "priority": order.Priority}, nil)

	return order, nil
}

func (s *OrderService) GetOrders(ctx context.Context, page, limit int) ([]*model.Order, int, error) {
	return s.repo.GetOrders(ctx, page, limit)
}

func (s *OrderService) GetOrder(ctx context.Context, orderNumber string) (*model.Order, error) {
	return s.repo.GetOrder(ctx, orderNumber)
}
