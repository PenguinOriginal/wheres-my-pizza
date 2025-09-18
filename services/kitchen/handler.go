package kitchen

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"

	"wheres-my-pizza/internal/logger"
	"wheres-my-pizza/internal/models"
	"wheres-my-pizza/internal/rabbitmq"
)

type OrderHandler struct {
	database     *pgxpool.Pool
	messageQueue *rabbitmq.Client
	logManager   *logger.Logger
	workerName   string
}

type OrderHandlerConfig struct {
	Database     *pgxpool.Pool
	MessageQueue *rabbitmq.Client
	LogManager   *logger.Logger
	WorkerName   string
}

func NewOrderHandler(config *OrderHandlerConfig) (*OrderHandler, error) {
	if config.Database == nil {
		return nil, fmt.Errorf("database connection is required")
	}
	if config.MessageQueue == nil {
		return nil, fmt.Errorf("message queue client is required")
	}
	if config.LogManager == nil {
		return nil, fmt.Errorf("log manager is required")
	}
	if config.WorkerName == "" {
		return nil, fmt.Errorf("worker name is required")
	}

	return &OrderHandler{
		database:     config.Database,
		messageQueue: config.MessageQueue,
		logManager:   config.LogManager,
		workerName:   config.WorkerName,
	}, nil
}

func (oh *OrderHandler) HandleOrder(ctx context.Context, orderMsg *models.OrderMessage, requestID string) error {
	// Проверяем, не обрабатывается ли заказ уже
	if inProgress, err := oh.checkOrderStatus(ctx, orderMsg.OrderNumber, requestID); err != nil {
		return fmt.Errorf("failed to check order status: %w", err)
	} else if inProgress {
		oh.logManager.Debug(requestID, "order_already_cooking",
			fmt.Sprintf("Order %s is already being processed", orderMsg.OrderNumber))
		return nil
	}

	// Переводим заказ в статус "готовится"
	if err := oh.setOrderCooking(ctx, orderMsg.OrderNumber, requestID); err != nil {
		return fmt.Errorf("failed to update order to cooking: %w", err)
	}

	// Отправляем уведомление о начале готовки
	if err := oh.broadcastStatusUpdate(ctx, orderMsg.OrderNumber, "received", "cooking", requestID); err != nil {
		oh.logManager.Error(requestID, "status_update_publish_failed",
			"Failed to publish cooking status update", err)
	}

	// Симулируем время готовки
	cookingDuration := oh.calculateCookingTime(orderMsg.OrderType)
	oh.logManager.Debug(requestID, "cooking_simulation_started",
		fmt.Sprintf("Simulating cooking for %v for order %s", cookingDuration, orderMsg.OrderNumber))

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(cookingDuration):
		// Готовка завершена
	}

	// Переводим заказ в статус "готов"
	if err := oh.setOrderReady(ctx, orderMsg.OrderNumber, requestID); err != nil {
		return fmt.Errorf("failed to update order to ready: %w", err)
	}

	// Отправляем уведомление о готовности
	if err := oh.broadcastStatusUpdate(ctx, orderMsg.OrderNumber, "cooking", "ready", requestID); err != nil {
		oh.logManager.Error(requestID, "status_update_publish_failed",
			"Failed to publish ready status update", err)
	}

	// Обновляем статистику работника
	if err := oh.updateWorkerStats(ctx, requestID); err != nil {
		oh.logManager.Error(requestID, "worker_stats_update_failed",
			"Failed to increment worker orders processed", err)
	}

	oh.logManager.Info(requestID, "order_processing_completed",
		fmt.Sprintf("Order %s processed successfully by worker %s", orderMsg.OrderNumber, oh.workerName))

	return nil
}

func (oh *OrderHandler) checkOrderStatus(ctx context.Context, orderNumber, requestID string) (bool, error) {
	conn, err := oh.database.Acquire(ctx)
	if err != nil {
		oh.logManager.Error(requestID, "db_connection_failed", "Failed to acquire database connection", err)
		return false, err
	}
	defer conn.Release()

	var status models.OrderStatus
	err = conn.QueryRow(ctx, `
		SELECT status FROM orders WHERE number = $1
	`, orderNumber).Scan(&status)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, fmt.Errorf("order %s not found", orderNumber)
		}
		oh.logManager.Error(requestID, "db_query_failed", "Failed to query order status", err)
		return false, err
	}

	return status == models.OrderStatusCooking, nil
}

func (oh *OrderHandler) setOrderCooking(ctx context.Context, orderNumber, requestID string) error {
	conn, err := oh.database.Acquire(ctx)
	if err != nil {
		oh.logManager.Error(requestID, "db_connection_failed", "Failed to acquire database connection", err)
		return err
	}
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	if err != nil {
		oh.logManager.Error(requestID, "db_transaction_failed", "Failed to begin transaction", err)
		return err
	}
	defer tx.Rollback(ctx)

	// Обновляем статус заказа
	_, err = tx.Exec(ctx, `
		UPDATE orders
		SET status = $1, processed_by = $2, updated_at = CURRENT_TIMESTAMP
		WHERE number = $3 AND status = $4
	`, models.OrderStatusCooking, oh.workerName, orderNumber, models.OrderStatusReceived)
	if err != nil {
		oh.logManager.Error(requestID, "order_update_failed", "Failed to update order status to cooking", err)
		return err
	}

	// Записываем в лог статусов
	_, err = tx.Exec(ctx, `
		INSERT INTO order_status_log (order_id, status, changed_by, changed_at)
		SELECT id, $1, $2, CURRENT_TIMESTAMP
		FROM orders
		WHERE number = $3
	`, models.OrderStatusCooking, oh.workerName, orderNumber)
	if err != nil {
		oh.logManager.Error(requestID, "status_log_insert_failed", "Failed to insert status log", err)
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		oh.logManager.Error(requestID, "db_transaction_commit_failed", "Failed to commit transaction", err)
		return err
	}

	oh.logManager.Debug(requestID, "order_status_updated",
		fmt.Sprintf("Order %s status updated to cooking", orderNumber))

	return nil
}

func (oh *OrderHandler) setOrderReady(ctx context.Context, orderNumber, requestID string) error {
	conn, err := oh.database.Acquire(ctx)
	if err != nil {
		oh.logManager.Error(requestID, "db_connection_failed", "Failed to acquire database connection", err)
		return err
	}
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	if err != nil {
		oh.logManager.Error(requestID, "db_transaction_failed", "Failed to begin transaction", err)
		return err
	}
	defer tx.Rollback(ctx)

	// Обновляем статус на "готов" и устанавливаем время завершения
	_, err = tx.Exec(ctx, `
		UPDATE orders
		SET status = $1, completed_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE number = $2 AND status = $3
	`, models.OrderStatusReady, orderNumber, models.OrderStatusCooking)
	if err != nil {
		oh.logManager.Error(requestID, "order_update_failed", "Failed to update order status to ready", err)
		return err
	}

	// Записываем в лог статусов
	_, err = tx.Exec(ctx, `
		INSERT INTO order_status_log (order_id, status, changed_by, changed_at)
		SELECT id, $1, $2, CURRENT_TIMESTAMP
		FROM orders
		WHERE number = $3
	`, models.OrderStatusReady, oh.workerName, orderNumber)
	if err != nil {
		oh.logManager.Error(requestID, "status_log_insert_failed", "Failed to insert status log", err)
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		oh.logManager.Error(requestID, "db_transaction_commit_failed", "Failed to commit transaction", err)
		return err
	}

	oh.logManager.Debug(requestID, "order_status_updated",
		fmt.Sprintf("Order %s status updated to ready", orderNumber))

	return nil
}

func (oh *OrderHandler) broadcastStatusUpdate(ctx context.Context, orderNumber, oldStatus, newStatus, requestID string) error {
	channel := oh.messageQueue.GetChannel()
	if channel == nil {
		return fmt.Errorf("message queue channel is not available")
	}

	now := time.Now()
	var estimatedCompletion *time.Time

	// Рассчитываем предполагаемое время завершения для статуса "готовится"
	if newStatus == "cooking" {
		orderType, err := oh.getOrderType(ctx, orderNumber, requestID)
		if err == nil {
			cookingDuration := oh.calculateCookingTime(orderType)
			completion := now.Add(cookingDuration)
			estimatedCompletion = &completion
		}
	}

	statusUpdate := &models.StatusUpdateMessage{
		OrderNumber:         orderNumber,
		OldStatus:           oldStatus,
		NewStatus:           newStatus,
		ChangedBy:           oh.workerName,
		Timestamp:           now,
		EstimatedCompletion: estimatedCompletion,
	}

	messageBody, err := statusUpdate.ToJSON()
	if err != nil {
		oh.logManager.Error(requestID, "message_serialization_failed", "Failed to serialize status update message", err)
		return err
	}

	err = channel.Publish(
		"notifications_fanout", // exchange
		"",                     // routing key (не используется в fanout)
		false,                  // mandatory
		false,                  // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			Body:         messageBody,
			DeliveryMode: amqp.Persistent,
			Timestamp:    now,
		},
	)
	if err != nil {
		oh.logManager.Error(requestID, "status_update_publish_failed", "Failed to publish status update", err)
		return err
	}

	oh.logManager.Debug(requestID, "status_update_published",
		fmt.Sprintf("Published status update for order %s: %s -> %s", orderNumber, oldStatus, newStatus))

	return nil
}

func (oh *OrderHandler) getOrderType(ctx context.Context, orderNumber, requestID string) (string, error) {
	conn, err := oh.database.Acquire(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Release()

	var orderType models.OrderType
	err = conn.QueryRow(ctx, `
		SELECT type FROM orders WHERE number = $1
	`, orderNumber).Scan(&orderType)
	if err != nil {
		oh.logManager.Error(requestID, "order_type_query_failed", "Failed to get order type", err)
		return "", err
	}

	return string(orderType), nil
}

func (oh *OrderHandler) updateWorkerStats(ctx context.Context, requestID string) error {
	conn, err := oh.database.Acquire(ctx)
	if err != nil {
		oh.logManager.Error(requestID, "db_connection_failed", "Failed to acquire database connection", err)
		return err
	}
	defer conn.Release()

	_, err = conn.Exec(ctx, `
		UPDATE workers
		SET orders_processed = orders_processed + 1, last_seen = CURRENT_TIMESTAMP
		WHERE name = $1
	`, oh.workerName)
	if err != nil {
		oh.logManager.Error(requestID, "worker_stats_update_failed", "Failed to increment orders processed", err)
		return err
	}

	oh.logManager.Debug(requestID, "worker_stats_updated", "Worker orders processed count incremented")
	return nil
}

func (oh *OrderHandler) calculateCookingTime(orderType string) time.Duration {
	switch orderType {
	case string(models.OrderTypeDineIn):
		return 8 * time.Second
	case string(models.OrderTypeTakeout):
		return 10 * time.Second
	case string(models.OrderTypeDelivery):
		return 12 * time.Second
	default:
		return 10 * time.Second
	}
}
