package pg

import (
	"context"
	"errors"
	"fmt"

	"wheres-my-pizza/internal/kitchen/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type WorkerRepository struct {
	db *pgxpool.Pool
}

func NewWorkerRepository(db *pgxpool.Pool) *WorkerRepository {
	return &WorkerRepository{db: db}
}

func (r *WorkerRepository) CreateOrUpdateWorker(ctx context.Context, name string, workerType string, orderTypes []string) (*model.Worker, error) {
	// Используем транзакцию для атомарности операции и предотвращения дубликатов
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var worker model.Worker

	// Сначала проверяем, есть ли уже онлайн воркер с таким именем
	checkQuery := `
        SELECT id, name, type, status, last_seen, orders_processed,
               CASE
                   WHEN NOW() - last_seen > INTERVAL '60 seconds' THEN 'offline'
                   ELSE status
               END as current_status
        FROM workers
        WHERE name = $1
    `

	var currentStatus string
	err = tx.QueryRow(ctx, checkQuery, name).Scan(
		&worker.ID,
		&worker.Name,
		&worker.Type,
		&worker.Status,
		&worker.LastSeen,
		&worker.OrdersProcessed,
		&currentStatus,
	)

	if err == nil {
		// Воркер существует, проверяем актуальный статус
		if currentStatus == "online" {
			return nil, fmt.Errorf("worker '%s' is already online", name)
		}
		// Воркер оффлайн, обновляем его статус
		updateQuery := `
            UPDATE workers
            SET type = $2, status = 'online', last_seen = NOW()
            WHERE name = $1
            RETURNING id, name, type, status, last_seen, orders_processed
        `

		err = tx.QueryRow(ctx, updateQuery, name, workerType).Scan(
			&worker.ID,
			&worker.Name,
			&worker.Type,
			&worker.Status,
			&worker.LastSeen,
			&worker.OrdersProcessed,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to update worker: %w", err)
		}
	} else if errors.Is(err, pgx.ErrNoRows) {
		// Воркер не найден, создаем нового
		insertQuery := `
            INSERT INTO workers (name, type, status, last_seen, orders_processed)
            VALUES ($1, $2, 'online', NOW(), 0)
            RETURNING id, name, type, status, last_seen, orders_processed
        `

		err = tx.QueryRow(ctx, insertQuery, name, workerType).Scan(
			&worker.ID,
			&worker.Name,
			&worker.Type,
			&worker.Status,
			&worker.LastSeen,
			&worker.OrdersProcessed,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to create worker: %w", err)
		}
	} else {
		return nil, fmt.Errorf("failed to check existing worker: %w", err)
	}

	// Коммитим транзакцию
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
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
