package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"wheres-my-pizza/cmd/kitchen"
	"wheres-my-pizza/cmd/notification"
	"wheres-my-pizza/cmd/order"
	"wheres-my-pizza/cmd/tracking"
	"wheres-my-pizza/pkg/logger"
	"wheres-my-pizza/pkg/postgres"
	"wheres-my-pizza/pkg/rabbitmq"
	"wheres-my-pizza/pkg/yaml"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mode := flag.String("mode", "", "Service mode (order-service, kitchen-worker, tracking-service, notification-subscriber)")
	orderPort := flag.Int("port", 3000, "HTTP port for order service")
	maxConcurrent := flag.Int("max-concurrent", 10, "Maximum number of concurrent requests")
	workerName := flag.String("worker-name", "", "Unique kitchen worker name")
	orderTypes := flag.String("order-types", "", "Comma-separated list of order types for this worker")
	prefetch := flag.Int("prefetch", 1, "RabbitMQ prefetch count")
	heartbeat := flag.Int("heartbeat-interval", 30, "Heartbeat interval in seconds")
	trackingPort := flag.Int("tracking-port", 3002, "HTTP port for tracking service")
	configPath := flag.String("config", "config/config.yaml", "Path to config file")

	flag.Parse()

	if *mode == "" {
		fmt.Println("Error: must provide --mode")
		os.Exit(1)
	}

	// Этот requestID уникален для каждого запуска сервиса и помогает отслеживать логи, связанные с этим запуском.
	requestID := fmt.Sprintf("startup-%d-%d", os.Getpid(), time.Now().UnixNano())

	// Позволяет переопределить путь к конфигурационному файлу через переменную окружения.
	if envConfigPath := os.Getenv("CONFIG_PATH"); envConfigPath != "" {
		*configPath = envConfigPath
	}

	// Загрузка конфигурации из YAML файла.
	cfg, err := yaml.LoadConfig(*configPath)
	if err != nil {
		logger.Log(logger.ERROR, *mode, "config_load_failed", "failed to load config", requestID, nil, err)
		os.Exit(1)
	}

	// Инициализация подключения к PostgreSQL.
	pg, err := postgres.New(ctx, cfg.Database)
	if err != nil {
		logger.Log(logger.ERROR, *mode, "db_connection_failed", "failed to connect to PostgreSQL", requestID, nil, err)
		os.Exit(1)
	}
	defer pg.Close()

	// Применение миграций к базе данных.
	if err := pg.RunMigrations(ctx, "./migrations"); err != nil {
		logger.Log(logger.ERROR, *mode, "migration_failed", "failed to run migrations", requestID, nil, err)
		os.Exit(1)
	}

	logger.Log(logger.INFO, *mode, "db_connected", "Connected to PostgreSQL database", requestID, nil, nil)

	var rmq *rabbitmq.RabbitMQ

	switch *mode {
	case "order-service":
		// Инициализация подключения к RabbitMQ для order service.
		rmq, err = rabbitmq.New(cfg.RabbitMQ)
		if err != nil {
			logger.Log(logger.ERROR, *mode, "rabbitmq_connection_failed", "failed to connect to RabbitMQ", requestID, nil, err)
			os.Exit(1)
		}
		logger.Log(logger.INFO, *mode, "rabbitmq_connected", "Connected to RabbitMQ", requestID, nil, nil)
		order.Run(ctx, pg.Pool, rmq, *orderPort, *maxConcurrent, requestID)
	case "kitchen-worker":
		if *workerName == "" {
			fmt.Println("Error: --worker-name is required for kitchen-worker")
			os.Exit(1)
		}
		var typesList []string
		if *orderTypes != "" {
			typesList = strings.Split(*orderTypes, ",")
			for i := range typesList {
				typesList[i] = strings.TrimSpace(typesList[i])
			}
		}
		// Инициализация подключения к RabbitMQ для kitchen worker.
		rmq, err = rabbitmq.New(cfg.RabbitMQ)
		if err != nil {
			logger.Log(logger.ERROR, *mode, "rabbitmq_connection_failed", "failed to connect to RabbitMQ", requestID, nil, err)
			os.Exit(1)
		}
		logger.Log(logger.INFO, *mode, "rabbitmq_connected", "Connected to RabbitMQ", requestID, nil, nil)
		kitchen.Run(ctx, pg.Pool, rmq, *workerName, typesList, *prefetch, *heartbeat, requestID)
	case "tracking-service":
		// Инициализация подключения к RabbitMQ для tracking service.
		rmq, err = rabbitmq.New(cfg.RabbitMQ)
		if err != nil {
			logger.Log(logger.ERROR, *mode, "rabbitmq_connection_failed", "failed to connect to RabbitMQ", requestID, nil, err)
			os.Exit(1)
		}
		logger.Log(logger.INFO, *mode, "rabbitmq_connected", "Connected to RabbitMQ", requestID, nil, nil)
		tracking.Run(ctx, pg.Pool, rmq, *trackingPort, requestID)
	case "notification-subscriber":
		// Инициализация подключения к RabbitMQ для notification subscriber.
		rmq, err = rabbitmq.New(cfg.RabbitMQ)
		if err != nil {
			logger.Log(logger.ERROR, *mode, "rabbitmq_connection_failed", "failed to connect to RabbitMQ", requestID, nil, err)
			os.Exit(1)
		}
		logger.Log(logger.INFO, *mode, "rabbitmq_connected", "Connected to RabbitMQ", requestID, nil, nil)
		notification.Run(ctx, rmq, requestID)
	default:
		fmt.Printf("Error: unknown mode '%s'\n", *mode)
		os.Exit(1)
	}

	// Обработка сигналов завершения для корректного завершения работы сервиса.
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
	logger.Log(logger.INFO, *mode, "shutdown_initiated", "received termination signal, shutting down...", requestID, nil, nil)
	cancel()

	// Cleanup RabbitMQ connection
	if rmq != nil {
		logger.Log(logger.INFO, *mode, "cleanup_rabbitmq", "closing RabbitMQ connection", requestID, nil, nil)
		rmq.Close()
	}

	// Даем время для graceful shutdown всех компонентов
	shutdownTimeout := 15 * time.Second
	logger.Log(logger.INFO, *mode, "shutdown_waiting", fmt.Sprintf("waiting %v for graceful shutdown", shutdownTimeout), requestID, nil, nil)
	time.Sleep(shutdownTimeout)
	logger.Log(logger.INFO, *mode, "shutdown_completed", "graceful shutdown completed", requestID, nil, nil)
}
