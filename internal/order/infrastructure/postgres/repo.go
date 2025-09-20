package postgres

import (
	"context"
	"fmt"

	"wheres-my-pizza/internal/order/model"

	summaryModel "wheres-my-pizza/internal/tracking/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OrderRepository struct {
	db *pgxpool.Pool
}

func NewOrderRepository(db *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{db: db}
}

func (r *OrderRepository) BeginTx(ctx context.Context) (pgx.Tx, error) {
	return r.db.Begin(ctx)
}

func (r *OrderRepository) CreateOrder(ctx context.Context, tx pgx.Tx, order *model.Order) (int, error) {
	query := `
		INSERT INTO orders (
			number, customer_name, type, table_number, delivery_address,
			total_amount, priority, status, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id
	`

	var id int
	err := tx.QueryRow(ctx, query,
		order.Number,
		order.CustomerName,
		string(order.Type),
		order.TableNumber,
		order.DeliveryAddress,
		order.TotalAmount,
		order.Priority,
		string(order.Status),
		order.CreatedAt,
		order.UpdatedAt,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("failed to create order: %w", err)
	}

	return id, nil
}

func (r *OrderRepository) CreateItem(ctx context.Context, tx pgx.Tx, item *model.OrderItem) (int, error) {
	query := `
		INSERT INTO order_items (order_id, name, quantity, price, created_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`

	var id int
	err := tx.QueryRow(ctx, query,
		item.OrderID,
		item.Name,
		item.Quantity,
		item.Price,
		item.CreatedAt,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("failed to create order item: %w", err)
	}

	return id, nil
}

func (r *OrderRepository) CreateLog(ctx context.Context, tx pgx.Tx, logEntry *model.OrderStatusLog) (int, error) {
	query := `
		INSERT INTO order_status_log (order_id, status, changed_by, changed_at, notes)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`

	var id int
	err := tx.QueryRow(ctx, query,
		logEntry.OrderID,
		string(logEntry.Status),
		logEntry.ChangedBy,
		logEntry.ChangedAt,
		logEntry.Notes,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("failed to create status log: %w", err)
	}

	return id, nil
}

func (r *OrderRepository) GetNextOrderSequence(ctx context.Context, tx pgx.Tx, date string) (int, error) {
	query := `
		INSERT INTO order_sequences (seq_date, last_seq)
		VALUES ($1, 1)
		ON CONFLICT (seq_date) 
		DO UPDATE SET last_seq = order_sequences.last_seq + 1
		RETURNING last_seq
	`

	var seq int
	err := tx.QueryRow(ctx, query, date).Scan(&seq)
	if err != nil {
		return 0, fmt.Errorf("failed to get next sequence: %w", err)
	}

	return seq, nil
}

func (r *OrderRepository) GetOrders(ctx context.Context, page, limit int) ([]*model.Order, int, error) {
	offset := (page - 1) * limit
	query := `
		SELECT id, number, customer_name, type, table_number, delivery_address, 
			total_amount, priority, status, processed_by, completed_at, created_at, updated_at
		FROM orders 
		ORDER BY created_at DESC 
		LIMIT $1 OFFSET $2
	`
	rows, err := r.db.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query orders: %w", err)
	}
	defer rows.Close()

	var orders []*model.Order
	for rows.Next() {
		var order model.Order
		err := rows.Scan(
			&order.ID, &order.Number, &order.CustomerName, &order.Type, &order.TableNumber, &order.DeliveryAddress,
			&order.TotalAmount, &order.Priority, &order.Status, &order.ProcessedBy, &order.CompletedAt, &order.CreatedAt, &order.UpdatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan order: %w", err)
		}
		orders = append(orders, &order)
	}

	countQuery := `SELECT COUNT(*) FROM orders`
	var total int
	err = r.db.QueryRow(ctx, countQuery).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count orders: %w", err)
	}

	return orders, total, nil
}

func (r *OrderRepository) GetOrder(ctx context.Context, orderNumber string) (*model.Order, error) {
	query := `
		SELECT id, number, customer_name, type, table_number, delivery_address, 
			total_amount, priority, status, processed_by, completed_at, created_at, updated_at
		FROM orders 
		WHERE number = $1
	`
	var order model.Order
	err := r.db.QueryRow(ctx, query, orderNumber).Scan(
		&order.ID, &order.Number, &order.CustomerName, &order.Type, &order.TableNumber, &order.DeliveryAddress,
		&order.TotalAmount, &order.Priority, &order.Status, &order.ProcessedBy, &order.CompletedAt, &order.CreatedAt, &order.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get order: %w", err)
	}

	itemsQuery := `SELECT id, name, quantity, price, created_at FROM order_items WHERE order_id = $1`
	rows, err := r.db.Query(ctx, itemsQuery, order.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to query order items: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var item model.OrderItem
		if err := rows.Scan(&item.ID, &item.Name, &item.Quantity, &item.Price, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan order item: %w", err)
		}
		item.OrderID = order.ID
		order.Items = append(order.Items, item)
	}

	return &order, nil
}

func (r *OrderRepository) GetOrderSummary(ctx context.Context, orderNumber string) (*summaryModel.OrderSummary, error) {
	query := `
        SELECT number, status, updated_at, processed_by,
               CASE 
                   WHEN status = 'cooking' THEN updated_at + INTERVAL '10 minutes'
                   ELSE NULL 
               END as estimated_completion
        FROM orders 
        WHERE number = $1
    `
	var summary summaryModel.OrderSummary
	err := r.db.QueryRow(ctx, query, orderNumber).Scan(
		&summary.Number,
		&summary.Status,
		&summary.UpdatedAt,
		&summary.ProcessedBy,
		&summary.EstimatedCompletion,
	)
	if err != nil {
		return nil, err
	}
	return &summary, nil
}

func (r *OrderRepository) GetOrderHistory(ctx context.Context, orderNumber string) ([]*model.OrderStatusLog, error) {
	query := `
        SELECT osl.status, osl.changed_at, osl.changed_by
        FROM order_status_log osl
        JOIN orders o ON osl.order_id = o.id
        WHERE o.number = $1
        ORDER BY osl.changed_at ASC
    `
	rows, err := r.db.Query(ctx, query, orderNumber)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []*model.OrderStatusLog
	for rows.Next() {
		var log model.OrderStatusLog
		if err := rows.Scan(&log.Status, &log.ChangedAt, &log.ChangedBy); err != nil {
			return nil, err
		}
		history = append(history, &log)
	}

	return history, nil
}

func (r *OrderRepository) UpdateOrderStatus(ctx context.Context, orderNumber string, status string, processedBy string) error {
	query := `UPDATE orders SET status = $1, processed_by = $2, updated_at = NOW() WHERE number = $3`
	_, err := r.db.Exec(ctx, query, status, processedBy, orderNumber)
	return err
}

func (r *OrderRepository) CreateStatusLog(ctx context.Context, orderNumber string, status string, changedBy string, notes *string) error {
	query := `
		INSERT INTO order_status_log (order_id, status, changed_by, changed_at, notes)
		SELECT id, $1, $2, NOW(), $3 FROM orders WHERE number = $4
	`
	_, err := r.db.Exec(ctx, query, status, changedBy, notes, orderNumber)
	return err
}

func (r *OrderRepository) GetOrderByNumber(ctx context.Context, orderNumber string) (*model.Order, error) {
	query := `
		SELECT id, number, customer_name, type, table_number, delivery_address, 
			   total_amount, priority, status, processed_by, completed_at
		FROM orders WHERE number = $1
	`

	var order model.Order
	err := r.db.QueryRow(ctx, query, orderNumber).Scan(
		&order.ID,
		&order.Number,
		&order.CustomerName,
		&order.Type,
		&order.TableNumber,
		&order.DeliveryAddress,
		&order.TotalAmount,
		&order.Priority,
		&order.Status,
		&order.ProcessedBy,
		&order.CompletedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get order: %w", err)
	}

	return &order, nil
}
