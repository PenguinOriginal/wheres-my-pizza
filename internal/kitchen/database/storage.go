package database

import (
	"context"
	"errors"
	"fmt"

	"wheres-my-pizza/internal/kitchen/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WorkerStorage управляет данными работников кухни в PostgreSQL
type WorkerStorage struct {
	dbPool *pgxpool.Pool
}

// NewWorkerStorage создает новый экземпляр хранилища работников
func NewWorkerStorage(dbPool *pgxpool.Pool) *WorkerStorage {
	return &WorkerStorage{dbPool: dbPool}
}

// CreateOrUpdateWorker создает нового работника или обновляет существующего
func (s *WorkerStorage) CreateOrUpdateWorker(ctx context.Context, name string, workerType string, orderTypes []string) (*model.Worker, error) {
	// Используем транзакцию для атомарности операции регистрации
	tx, err := s.dbPool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to start database transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var worker model.Worker

	// Попытка обновления существующего работника кухни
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
		if errors.Is(err, pgx.ErrNoRows) {
			// Работник не найден, создаем новую запись в БД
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
				return nil, fmt.Errorf("failed to register new kitchen worker: %w", err)
			}
		} else {
			return nil, fmt.Errorf("failed to update kitchen worker status: %w", err)
		}
	}

	// Фиксируем изменения в базе данных
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit worker registration: %w", err)
	}

	worker.OrderTypes = orderTypes
	return &worker, nil
}

// UpdateWorkerHeartbeat обновляет время последней активности работника
func (s *WorkerStorage) UpdateWorkerHeartbeat(ctx context.Context, id int) error {
	query := `UPDATE workers SET last_seen = NOW(), status = 'online' WHERE id = $1`
	_, err := s.dbPool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to update worker heartbeat: %w", err)
	}
	return nil
}

// SetWorkerOffline помечает работника как неактивного
func (s *WorkerStorage) SetWorkerOffline(ctx context.Context, id int) error {
	query := `UPDATE workers SET status = 'offline', last_seen = NOW() WHERE id = $1`
	_, err := s.dbPool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to set worker offline: %w", err)
	}
	return nil
}

// IncrementProcessedOrders увеличивает счетчик обработанных заказов
func (s *WorkerStorage) IncrementProcessedOrders(ctx context.Context, id int) error {
	query := `UPDATE workers SET orders_processed = orders_processed + 1 WHERE id = $1`
	_, err := s.dbPool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to increment processed orders counter: %w", err)
	}
	return nil
}

// GetAllWorkersStatus возвращает статус всех работников кухни
func (s *WorkerStorage) GetAllWorkersStatus(ctx context.Context) ([]*model.Worker, error) {
	// Запрос включает проверку актуальности статуса по времени последней активности
	query := `
        SELECT id, name, type, status, orders_processed, last_seen,
               CASE
                   WHEN NOW() - last_seen > INTERVAL '60 seconds' THEN 'offline'
                   ELSE status
               END as current_status
        FROM workers
        ORDER BY name
    `

	rows, err := s.dbPool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch workers status: %w", err)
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
			return nil, fmt.Errorf("failed to scan worker data: %w", err)
		}

		// Применяем актуальный статус работника
		w.Status = currentStatus
		workers = append(workers, &w)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error while iterating workers: %w", err)
	}

	return workers, nil
}