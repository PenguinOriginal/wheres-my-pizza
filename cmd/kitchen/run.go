package kitchen

import (
	"context"
	"os"
	"time"

	"wheres-my-pizza/internal/kitchen/infrastructure/pg"
	"wheres-my-pizza/internal/kitchen/infrastructure/rmq"
	"wheres-my-pizza/internal/kitchen/service"
	"wheres-my-pizza/pkg/logger"
	"wheres-my-pizza/pkg/rabbitmq"

	orderPG "wheres-my-pizza/internal/order/infrastructure/pg"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(ctx context.Context, pgxPool *pgxpool.Pool, rabbitmq *rabbitmq.RabbitMQ, workerName string, orderTypes []string, prefetch int, heartbeatInterval int, rid string) {
	workerRepo := pg.NewWorkerRepository(pgxPool)
	orderRepo := orderPG.NewOrderRepository(pgxPool)
	statusPublisher, err := rmq.NewStatusPublisher(rabbitmq)
	if err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "status_publisher_init_failed", "failed to initialize status publisher", rid, nil, err)
		return
	}

	kitchenService := service.NewKitchenService(workerRepo, orderRepo, statusPublisher)

	worker, err := kitchenService.RegisterWorker(ctx, workerName, orderTypes)
	if err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "worker_registration_failed", "failed to register worker", rid,
			map[string]interface{}{"worker_name": workerName}, err)
		os.Exit(1)
	}

	logger.Log(logger.INFO, "kitchen-worker", "worker_registered", "worker registered successfully", rid,
		map[string]interface{}{
			"worker_name":  worker.Name,
			"worker_type":  worker.Type,
			"order_types":  orderTypes,
			"prefetch":     prefetch,
			"heartbeat_ms": heartbeatInterval * 1000,
		}, nil)

	heartbeatCtx, stopHeartbeat := context.WithCancel(ctx)
	go func() {
		ticker := time.NewTicker(time.Duration(heartbeatInterval) * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				if err := kitchenService.SendHeartbeat(ctx, worker.ID); err != nil {
					logger.Log(logger.ERROR, "kitchen-worker", "heartbeat_failed", "failed to send heartbeat", rid,
						map[string]interface{}{"worker_id": worker.ID}, err)
				}
			case <-heartbeatCtx.Done():
				return
			}
		}
	}()

	consumer, err := rmq.NewOrderConsumer(rabbitmq, prefetch, orderTypes)
	if err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "consumer_init_failed", "failed to initialize consumer", rid, nil, err)
		stopHeartbeat()
		return
	}

	err = kitchenService.StartConsuming(ctx, consumer, worker, prefetch)
	if err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "consuming_failed",
			"failed to consume orders", rid, nil, err)
		stopHeartbeat()
		return
	}

	// Graceful shutdown handling
	<-ctx.Done()
	logger.Log(logger.INFO, "kitchen-worker", "shutdown_initiated", "received termination signal", rid, nil, nil)

	// Stop heartbeat
	stopHeartbeat()

	// Stop consuming new messages
	if err := consumer.Close(); err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "consumer_close_failed", "failed to close consumer", rid, nil, err)
	}

	// Mark worker as offline
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := kitchenService.MarkWorkerOffline(shutdownCtx, worker.ID); err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "shutdown_failed", "failed to mark worker offline", rid,
			map[string]interface{}{"worker_id": worker.ID}, err)
	}

	logger.Log(logger.INFO, "kitchen-worker", "shutdown_completed", "worker shutdown completed gracefully", rid, nil, nil)
}
