package kitchen

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"wheres-my-pizza/internal/logger"
	"wheres-my-pizza/internal/models"
)

type HealthManager struct {
	database   *pgxpool.Pool
	logManager *logger.Logger
	workerName string
	interval   time.Duration
}

type HealthConfig struct {
	Database   *pgxpool.Pool
	LogManager *logger.Logger
	WorkerName string
	Interval   time.Duration
}

func NewHealthManager(config *HealthConfig) *HealthManager {
	return &HealthManager{
		database:   config.Database,
		logManager: config.LogManager,
		workerName: config.WorkerName,
		interval:   config.Interval,
	}
}

func (hm *HealthManager) Start(ctx context.Context, stopSignal <-chan struct{}) {
	requestID := fmt.Sprintf("health-%d", time.Now().UnixNano())
	hm.logManager.Info(requestID, "health_monitoring_started",
		fmt.Sprintf("Health monitoring started for worker %s with interval %v", hm.workerName, hm.interval))

	ticker := time.NewTicker(hm.interval)
	defer ticker.Stop()

	// Отправляем первый health check сразу
	if err := hm.reportHealth(ctx, requestID); err != nil {
		hm.logManager.Error(requestID, "health_check_failed", "Failed to send initial health check", err)
	}

	for {
		select {
		case <-ctx.Done():
			hm.logManager.Info(requestID, "health_monitoring_stopped", "Health monitoring stopped due to context cancellation")
			return
		case <-stopSignal:
			hm.logManager.Info(requestID, "health_monitoring_stopped", "Health monitoring stopped due to shutdown signal")
			return
		case <-ticker.C:
			if err := hm.reportHealth(ctx, requestID); err != nil {
				hm.logManager.Error(requestID, "health_check_failed", "Failed to send health check", err)
				// Продолжаем работу даже при ошибках health check
			}
		}
	}
}

func (hm *HealthManager) reportHealth(ctx context.Context, requestID string) error {
	// Создаем контекст с таймаутом для операции с БД
	dbCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	conn, err := hm.database.Acquire(dbCtx)
	if err != nil {
		return fmt.Errorf("failed to acquire database connection: %w", err)
	}
	defer conn.Release()

	// Обновляем last_seen и убеждаемся, что статус online
	_, err = conn.Exec(dbCtx, `
		UPDATE workers
		SET last_seen = CURRENT_TIMESTAMP, status = $1
		WHERE name = $2
	`, models.WorkerStatusOnline, hm.workerName)
	if err != nil {
		return fmt.Errorf("failed to update worker health status: %w", err)
	}

	hm.logManager.Debug(requestID, "health_check_sent",
		fmt.Sprintf("Health check sent for worker %s", hm.workerName))

	return nil
}
