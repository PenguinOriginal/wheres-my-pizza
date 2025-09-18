package kitchen

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"

	"wheres-my-pizza/internal/logger"
	"wheres-my-pizza/internal/models"
	"wheres-my-pizza/internal/rabbitmq"
)

type KitchenWorker struct {
	workerName        string
	workerType        models.WorkerType
	specializations   []models.OrderType
	heartbeatInterval time.Duration
	prefetchLimit     int

	database     *pgxpool.Pool
	messageQueue *rabbitmq.Client
	logManager   *logger.Logger

	orderHandler  *OrderHandler
	healthManager *HealthManager
	shutdown      chan struct{}
	shutdownOnce  sync.Once
	workerGroup   sync.WaitGroup
}

type KitchenWorkerConfig struct {
	WorkerName        string
	Specializations   []models.OrderType
	HeartbeatInterval time.Duration
	PrefetchLimit     int
	Database          *pgxpool.Pool
	MessageQueue      *rabbitmq.Client
}

func NewKitchenWorker(config *KitchenWorkerConfig) (*KitchenWorker, error) {
	if config.WorkerName == "" {
		return nil, fmt.Errorf("worker name is required")
	}

	workerType := models.DetermineWorkerType(config.Specializations)

	worker := &KitchenWorker{
		workerName:        config.WorkerName,
		workerType:        workerType,
		specializations:   config.Specializations,
		heartbeatInterval: config.HeartbeatInterval,
		prefetchLimit:     config.PrefetchLimit,
		database:          config.Database,
		messageQueue:      config.MessageQueue,
		logManager:        logger.NewLogger("kitchen-worker"),
		shutdown:          make(chan struct{}),
	}

	orderHandler, err := NewOrderHandler(&OrderHandlerConfig{
		Database:     config.Database,
		MessageQueue: config.MessageQueue,
		LogManager:   worker.logManager,
		WorkerName:   config.WorkerName,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create order handler: %w", err)
	}
	worker.orderHandler = orderHandler

	healthManager := NewHealthManager(&HealthConfig{
		Database:   config.Database,
		LogManager: worker.logManager,
		WorkerName: config.WorkerName,
		Interval:   config.HeartbeatInterval,
	})
	worker.healthManager = healthManager

	return worker, nil
}

func (kw *KitchenWorker) Start(ctx context.Context) error {
	requestID := generateWorkerRequestID()

	// 1. Регистрируем работника в БД
	if err := kw.registerWorker(ctx, requestID); err != nil {
		return fmt.Errorf("failed to register worker: %w", err)
	}

	// 2. Настраиваем обработку сигналов для graceful shutdown
	kw.setupGracefulShutdown()

	// 3. Запускаем систему мониторинга здоровья
	kw.workerGroup.Add(1)
	go func() {
		defer kw.workerGroup.Done()
		kw.healthManager.Start(ctx, kw.shutdown)
	}()

	// 4. Запускаем обработку сообщений
	kw.workerGroup.Add(1)
	go func() {
		defer kw.workerGroup.Done()
		if err := kw.startMessageConsumption(ctx, requestID); err != nil {
			kw.logManager.Error(requestID, "message_consumption_failed", "Message consumption failed", err)
		}
	}()

	kw.logManager.Info(requestID, "worker_started", fmt.Sprintf("Kitchen worker '%s' started successfully", kw.workerName))

	return nil
}

func (kw *KitchenWorker) registerWorker(ctx context.Context, requestID string) error {
	conn, err := kw.database.Acquire(ctx)
	if err != nil {
		kw.logManager.Error(requestID, "db_connection_failed", "Failed to acquire database connection", err)
		return err
	}
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	if err != nil {
		kw.logManager.Error(requestID, "db_transaction_failed", "Failed to begin transaction", err)
		return err
	}
	defer tx.Rollback(ctx)

	// Проверяем, есть ли уже работник с таким именем
	var existingWorker models.Worker
	err = tx.QueryRow(ctx, `
		SELECT id, name, type, status, last_seen, orders_processed
		FROM workers
		WHERE name = $1
	`, kw.workerName).Scan(
		&existingWorker.ID,
		&existingWorker.Name,
		&existingWorker.Type,
		&existingWorker.Status,
		&existingWorker.LastSeen,
		&existingWorker.OrdersProcessed,
	)

	if err == nil {
		// Работник существует
		if existingWorker.Status == models.WorkerStatusOnline {
			kw.logManager.Error(requestID, "worker_registration_failed",
				fmt.Sprintf("Worker with name '%s' is already online", kw.workerName), nil)
			return fmt.Errorf("worker with name '%s' is already online", kw.workerName)
		}

		// Обновляем существующего offline работника
		_, err = tx.Exec(ctx, `
			UPDATE workers
			SET type = $1, status = $2, last_seen = CURRENT_TIMESTAMP
			WHERE name = $3
		`, kw.workerType, models.WorkerStatusOnline, kw.workerName)
		if err != nil {
			kw.logManager.Error(requestID, "worker_registration_failed", "Failed to update existing worker", err)
			return err
		}
	} else {
		// Создаем нового работника
		_, err = tx.Exec(ctx, `
			INSERT INTO workers (name, type, status, last_seen, orders_processed)
			VALUES ($1, $2, $3, CURRENT_TIMESTAMP, 0)
		`, kw.workerName, kw.workerType, models.WorkerStatusOnline)
		if err != nil {
			kw.logManager.Error(requestID, "worker_registration_failed", "Failed to insert new worker", err)
			return err
		}
	}

	if err = tx.Commit(ctx); err != nil {
		kw.logManager.Error(requestID, "db_transaction_failed", "Failed to commit worker registration", err)
		return err
	}

	kw.logManager.Info(requestID, "worker_registered", fmt.Sprintf("Worker '%s' registered successfully", kw.workerName))
	return nil
}

func (kw *KitchenWorker) startMessageConsumption(ctx context.Context, requestID string) error {
	channel := kw.messageQueue.GetChannel()
	if channel == nil {
		return fmt.Errorf("message queue channel is not available")
	}

	// Устанавливаем prefetch limit
	if err := channel.Qos(kw.prefetchLimit, 0, false); err != nil {
		kw.logManager.Error(requestID, "rabbitmq_qos_failed", "Failed to set QoS", err)
		return err
	}

	// Определяем очереди для обработки на основе специализации работника
	targetQueues := kw.determineTargetQueues()

	for _, queueName := range targetQueues {
		kw.workerGroup.Add(1)
		go func(queue string) {
			defer kw.workerGroup.Done()
			kw.consumeFromQueue(ctx, queue, requestID)
		}(queueName)
	}

	kw.logManager.Info(requestID, "message_consumption_started",
		fmt.Sprintf("Started consuming from queues: %v", targetQueues))

	return nil
}

func (kw *KitchenWorker) determineTargetQueues() []string {
	if len(kw.specializations) == 0 {
		// Универсальный работник - обрабатывает все очереди
		return []string{
			"kitchen_queue",
			"kitchen_dine_in_queue",
			"kitchen_takeout_queue",
			"kitchen_delivery_queue",
		}
	}

	// Специализированный работник - определенные очереди
	var queues []string
	for _, orderType := range kw.specializations {
		switch orderType {
		case models.OrderTypeDineIn:
			queues = append(queues, "kitchen_dine_in_queue")
		case models.OrderTypeTakeout:
			queues = append(queues, "kitchen_takeout_queue")
		case models.OrderTypeDelivery:
			queues = append(queues, "kitchen_delivery_queue")
		}
	}

	// Также обрабатываем общую очередь
	queues = append(queues, "kitchen_queue")

	return queues
}

func (kw *KitchenWorker) consumeFromQueue(ctx context.Context, queueName, requestID string) {
	channel := kw.messageQueue.GetChannel()

	messages, err := channel.Consume(
		queueName, // queue
		"",        // consumer
		false,     // auto-ack
		false,     // exclusive
		false,     // no-local
		false,     // no-wait
		nil,       // args
	)
	if err != nil {
		kw.logManager.Error(requestID, "rabbitmq_consume_failed",
			fmt.Sprintf("Failed to start consuming from queue %s", queueName), err)
		return
	}

	kw.logManager.Info(requestID, "queue_consumption_started",
		fmt.Sprintf("Started consuming from queue %s", queueName))

	for {
		select {
		case <-kw.shutdown:
			return
		case <-ctx.Done():
			return
		case msg, ok := <-messages:
			if !ok {
				kw.logManager.Info(requestID, "queue_consumption_stopped",
					fmt.Sprintf("Queue %s consumption stopped", queueName))
				return
			}

			kw.handleMessage(ctx, msg, requestID)
		}
	}
}

func (kw *KitchenWorker) handleMessage(ctx context.Context, msg amqp.Delivery, requestID string) {
	// Парсим сообщение заказа
	var orderMsg models.OrderMessage
	if err := orderMsg.FromJSON(msg.Body); err != nil {
		kw.logManager.Error(requestID, "message_parsing_failed", "Failed to parse order message", err)
		msg.Nack(false, false) // Не возвращаем в очередь поврежденные сообщения
		return
	}

	// Проверяем, может ли работник обработать этот тип заказа
	if !kw.canHandleOrderType(orderMsg.OrderType) {
		kw.logManager.Debug(requestID, "order_type_not_supported",
			fmt.Sprintf("Worker %s cannot process order type %s", kw.workerName, orderMsg.OrderType))
		msg.Nack(false, true) // Возвращаем в очередь для других работников
		return
	}

	kw.logManager.Debug(requestID, "order_processing_started",
		fmt.Sprintf("Processing order %s", orderMsg.OrderNumber))

	// Обрабатываем заказ
	if err := kw.orderHandler.HandleOrder(ctx, &orderMsg, requestID); err != nil {
		kw.logManager.Error(requestID, "message_processing_failed",
			fmt.Sprintf("Failed to process order %s", orderMsg.OrderNumber), err)
		msg.Nack(false, true) // Возвращаем в очередь для повторной попытки
		return
	}

	// Подтверждаем успешную обработку
	if err := msg.Ack(false); err != nil {
		kw.logManager.Error(requestID, "message_ack_failed", "Failed to acknowledge message", err)
	}

	kw.logManager.Debug(requestID, "order_completed",
		fmt.Sprintf("Order %s processed successfully", orderMsg.OrderNumber))
}

func (kw *KitchenWorker) canHandleOrderType(orderType string) bool {
	if len(kw.specializations) == 0 {
		// Универсальный работник может обрабатывать все типы заказов
		return true
	}

	// Проверяем специализацию работника
	for _, supportedType := range kw.specializations {
		if string(supportedType) == orderType {
			return true
		}
	}

	return false
}

func (kw *KitchenWorker) setupGracefulShutdown() {
	signalChannel := make(chan os.Signal, 1)
	signal.Notify(signalChannel, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-signalChannel
		kw.Shutdown()
	}()
}

func (kw *KitchenWorker) Shutdown() {
	kw.shutdownOnce.Do(func() {
		requestID := generateWorkerRequestID()
		kw.logManager.Info(requestID, "graceful_shutdown", "Starting graceful shutdown")

		// Сигнализируем всем горутинам о завершении
		close(kw.shutdown)

		// Устанавливаем статус работника как offline в БД
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := kw.setWorkerOffline(ctx, requestID); err != nil {
			kw.logManager.Error(requestID, "worker_offline_failed", "Failed to set worker offline", err)
		}

		// Ждем завершения всех горутин
		kw.workerGroup.Wait()

		kw.logManager.Info(requestID, "graceful_shutdown_completed", "Graceful shutdown completed")
	})
}

func (kw *KitchenWorker) setWorkerOffline(ctx context.Context, requestID string) error {
	conn, err := kw.database.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	_, err = conn.Exec(ctx, `
		UPDATE workers
		SET status = $1, last_seen = CURRENT_TIMESTAMP
		WHERE name = $2
	`, models.WorkerStatusOffline, kw.workerName)
	if err != nil {
		return err
	}

	kw.logManager.Info(requestID, "worker_set_offline", "Worker status set to offline")
	return nil
}

func (kw *KitchenWorker) Wait() {
	kw.workerGroup.Wait()
}

func generateWorkerRequestID() string {
	return fmt.Sprintf("worker-%d", time.Now().UnixNano())
}
