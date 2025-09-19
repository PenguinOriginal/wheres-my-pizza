package kitchen

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"wheres-my-pizza/internal/kitchen/database"
	"wheres-my-pizza/internal/kitchen/handler"
	"wheres-my-pizza/internal/kitchen/messaging"
	"wheres-my-pizza/pkg/logger"
	"wheres-my-pizza/pkg/rabbitmq"

	orderDB "wheres-my-pizza/internal/order/infrastructure/pg"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(ctx context.Context, pgxPool *pgxpool.Pool, rabbitmq *rabbitmq.RabbitMQ, workerName string, orderTypes []string, prefetch int, heartbeatInterval int, rid string) {
	// Инициализируем репозитории данных
	workerStorage := database.NewWorkerStorage(pgxPool)
	orderStorage := orderDB.NewOrderRepository(pgxPool)

	// Настраиваем публикацию статусов
	statusNotifier, err := messaging.NewStatusNotifier(rabbitmq)
	if err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "status_notifier_init_failed", "failed to initialize status notifier", rid, nil, err)
		return
	}

	// Создаем обработчик кухонных заказов
	kitchenHandler := handler.NewKitchenHandler(workerStorage, orderStorage, statusNotifier)

	// Регистрируем работника кухни
	worker, err := kitchenHandler.RegisterKitchenWorker(ctx, workerName, orderTypes)
	if err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "worker_registration_failed", "failed to register kitchen worker", rid,
			map[string]interface{}{"worker_name": workerName}, err)
		os.Exit(1)
	}

	logger.Log(logger.INFO, "kitchen-worker", "worker_registered", "kitchen worker registered successfully", rid,
		map[string]interface{}{
			"worker_name":  worker.Name,
			"worker_type":  worker.Type,
			"order_types":  orderTypes,
			"prefetch":     prefetch,
			"heartbeat_ms": heartbeatInterval * 1000,
		}, nil)

	// Запускаем мониторинг жизнедеятельности работника
	heartbeatCtx, stopHeartbeat := context.WithCancel(ctx)
	go func() {
		ticker := time.NewTicker(time.Duration(heartbeatInterval) * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				if err := kitchenHandler.SendWorkerHeartbeat(ctx, worker.ID); err != nil {
					logger.Log(logger.ERROR, "kitchen-worker", "heartbeat_failed", "failed to send worker heartbeat", rid,
						map[string]interface{}{"worker_id": worker.ID}, err)
				}
			case <-heartbeatCtx.Done():
				return
			}
		}
	}()

	// Настраиваем получение заказов из очереди
	orderConsumer, err := messaging.NewOrderConsumer(rabbitmq, prefetch, orderTypes)
	if err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "consumer_init_failed", "failed to initialize order consumer", rid, nil, err)
		stopHeartbeat()
		return
	}

	// Начинаем обработку заказов
	err = kitchenHandler.StartOrderProcessing(ctx, orderConsumer, worker, prefetch)
	if err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "order_processing_failed",
			"failed to start order processing", rid, nil, err)
		stopHeartbeat()
		return
	}

	// Обработка сигналов завершения
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		logger.Log(logger.INFO, "kitchen-worker", "shutdown_initiated", "received termination signal", rid, nil, nil)
		stopHeartbeat()

		// Отмечаем работника как оффлайн при завершении
		if err := kitchenHandler.SetWorkerOffline(ctx, worker.ID); err != nil {
			logger.Log(logger.ERROR, "kitchen-worker", "shutdown_failed", "failed to set worker offline", rid,
				map[string]interface{}{"worker_id": worker.ID}, err)
		}

		os.Exit(0)
	}()
}
