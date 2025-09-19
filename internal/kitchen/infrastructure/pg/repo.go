package pg

import (
	"context"
	"fmt"

	"restaurant-system/internal/kitchen/model"

	"github.com/jackc/pgx/v5/pgxpool"
)

type WorkerRepository struct {
	db *pgxpool.Pool
}

func NewWorkerRepository(db *pgxpool.Pool) *WorkerRepository {
	return &WorkerRepository{db: db}
}

func (r *WorkerRepository) CreateOrUpdateWorker(ctx context.Context, name string, workerType string, orderTypes []string) (*model.Worker, error) {
	query := `
        INSERT INTO workers (name, type, status, last_seen, orders_processed)
        VALUES ($1, $2, 'online', NOW(), 0)
        ON CONFLICT (name) 
        DO UPDATE SET 
            type = EXCLUDED.type,
            status = 'online',
            last_seen = NOW()
        RETURNING id, name, type, status, last_seen, orders_processed
    `

	var worker model.Worker
	err := r.db.QueryRow(ctx, query, name, workerType).Scan(
		&worker.ID,
		&worker.Name,
		&worker.Type,
		&worker.Status,
		&worker.LastSeen,
		&worker.OrdersProcessed,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create/update worker: %w", err)
	}

	worker.OrderTypes = orderTypes
	return &worker, nil
}

func (r *WorkerRepository) UpdateWorkerHeartbeat(ctx context.Context, id int) error {
	query := `UPDATE workers SET last_seen = NOW(), status = 'online' WHERE id = $1`
	_, err := r.db.Exec(ctx, query, id)
	return err
}

func (r *WorkerRepository) MarkWorkerOffline(ctx context.Context, id int) error {
	query := `UPDATE workers SET status = 'offline', last_seen = NOW() WHERE id = $1`
	_, err := r.db.Exec(ctx, query, id)
	return err
}

func (r *WorkerRepository) IncrementOrdersProcessed(ctx context.Context, id int) error {
	query := `UPDATE workers SET orders_processed = orders_processed + 1 WHERE id = $1`
	_, err := r.db.Exec(ctx, query, id)
	return err
}

func (r *WorkerRepository) GetWorkersStatus(ctx context.Context) ([]*model.Worker, error) {
	query := `
        SELECT id, name, type, status, orders_processed, last_seen,
               CASE 
                   WHEN NOW() - last_seen > INTERVAL '60 seconds' THEN 'offline'
                   ELSE status
               END as current_status
        FROM workers
        ORDER BY name
    `

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query workers status: %w", err)
	}
	defer rows.Close()

	var workers []*model.Worker
	for rows.Next() {
		var w model.Worker
		var currentStatus string

		if err := rows.Scan(
			&w.ID,
			&w.Name,
			&w.Type,
			&w.Status,
			&w.OrdersProcessed,
			&w.LastSeen,
			&currentStatus,
		); err != nil {
			return nil, fmt.Errorf("failed to scan worker: %w", err)
		}

		// перезаписываем статус на актуальный
		w.Status = currentStatus
		workers = append(workers, &w)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return workers, nil
}
