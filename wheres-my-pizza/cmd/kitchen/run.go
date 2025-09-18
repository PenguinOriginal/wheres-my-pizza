package kitchen

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"restaurant-system/internal/kitchen/infrastructure/pg"
	"restaurant-system/internal/kitchen/infrastructure/rmq"
	"restaurant-system/internal/kitchen/service"
	"restaurant-system/pkg/logger"
	"restaurant-system/pkg/rabbitmq"

	orderPG "restaurant-system/internal/order/infrastructure/pg"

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

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		logger.Log(logger.INFO, "kitchen-worker", "shutdown_initiated", "received termination signal", rid, nil, nil)
		stopHeartbeat()

		if err := kitchenService.MarkWorkerOffline(ctx, worker.ID); err != nil {
			logger.Log(logger.ERROR, "kitchen-worker", "shutdown_failed", "failed to mark worker offline", rid,
				map[string]interface{}{"worker_id": worker.ID}, err)
		}

		os.Exit(0)
	}()
}
