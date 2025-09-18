package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"wheres-my-pizza/internal/config"
	"wheres-my-pizza/internal/database"
	"wheres-my-pizza/internal/models"
	"wheres-my-pizza/internal/rabbitmq"
	"wheres-my-pizza/services/kitchen"
	"wheres-my-pizza/services/notification"
)

func main() {
	// Определяем флаги командной строки
	var (
		mode              = flag.String("mode", "", "Service mode: kitchen-worker, notification-subscriber, migrate")
		workerName        = flag.String("worker-name", "", "Name of the kitchen worker")
		orderTypes        = flag.String("order-types", "", "Comma-separated order types for worker specialization")
		heartbeatInterval = flag.Int("heartbeat-interval", 30, "Heartbeat interval in seconds")
		prefetchCount     = flag.Int("prefetch", 1, "RabbitMQ prefetch count")
	)
	flag.Parse()

	if *mode == "" {
		log.Fatal("❌ Mode is required. Use --mode=kitchen-worker, --mode=notification-subscriber, or --mode=migrate")
	}

	// Загружаем конфигурацию
	cfg := config.Load()

	// Выводим DSN для отладки (без пароля)
	dsn := cfg.Postgres.DSN()
	log.Printf("🔗 Connecting to database: %s", maskPassword(dsn))

	// Подключение к Postgres
	db, err := database.NewConnection(dsn)
	if err != nil {
		log.Fatalf("❌ Failed to connect to Postgres: %v", err)
	}
	defer db.Close()
	log.Println("✅ Connected to Postgres")

	ctx := context.Background()

	// Автоматически выполняем миграции при каждом запуске
	if err := runMigrations(ctx, db); err != nil {
		log.Fatalf("❌ Auto-migrations failed: %v", err)
	}

	switch *mode {
	case "migrate":
		// Миграции уже выполнены выше, просто завершаем
		log.Println("✅ Migrations completed successfully!")
		return

	case "kitchen-worker":
		// Подключение к RabbitMQ только для worker'ов
		rabbitClient := rabbitmq.NewClient(cfg.RabbitMQ.URL())
		if err := rabbitClient.Connect(); err != nil {
			log.Fatalf("❌ Failed to connect to RabbitMQ: %v", err)
		}
		defer rabbitClient.Close()
		log.Println("✅ Connected to RabbitMQ")

		if err := runKitchenWorker(ctx, db, rabbitClient, *workerName, *orderTypes, *heartbeatInterval, *prefetchCount); err != nil {
			log.Fatalf("❌ Kitchen worker failed: %v", err)
		}

	case "notification-subscriber":
		// Подключение к RabbitMQ только для subscriber'ов
		rabbitClient := rabbitmq.NewClient(cfg.RabbitMQ.URL())
		if err := rabbitClient.Connect(); err != nil {
			log.Fatalf("❌ Failed to connect to RabbitMQ: %v", err)
		}
		defer rabbitClient.Close()
		log.Println("✅ Connected to RabbitMQ")

		if err := runNotificationSubscriber(ctx, rabbitClient); err != nil {
			log.Fatalf("❌ Notification subscriber failed: %v", err)
		}

	default:
		log.Fatalf("❌ Unknown mode: %s. Supported modes: kitchen-worker, notification-subscriber, migrate", *mode)
	}
}

func runMigrations(ctx context.Context, db *pgxpool.Pool) error {
	migrationRunner := database.NewMigrationRunner(db)
	if err := migrationRunner.RunMigrations(ctx, "migrations"); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}
	return nil
}

func runKitchenWorker(ctx context.Context, db *pgxpool.Pool, rabbitClient *rabbitmq.Client, workerName, orderTypesStr string, heartbeatInterval, prefetchCount int) error {
	if workerName == "" {
		return fmt.Errorf("worker name is required for kitchen-worker mode")
	}

	// Парсим типы заказов для специализации
	var specializations []models.OrderType
	if orderTypesStr != "" {
		types, err := parseOrderTypes(orderTypesStr)
		if err != nil {
			return fmt.Errorf("failed to parse order types: %w", err)
		}
		specializations = types
	}

	// Создаем kitchen worker
	worker, err := kitchen.NewKitchenWorker(&kitchen.KitchenWorkerConfig{
		WorkerName:        workerName,
		Specializations:   specializations,
		HeartbeatInterval: time.Duration(heartbeatInterval) * time.Second,
		PrefetchLimit:     prefetchCount,
		Database:          db,
		MessageQueue:      rabbitClient,
	})
	if err != nil {
		return fmt.Errorf("failed to create kitchen worker: %w", err)
	}

	log.Printf("🍳 Starting kitchen worker '%s'", workerName)
	if len(specializations) > 0 {
		log.Printf("   Specializations: %v", specializations)
	} else {
		log.Printf("   Type: Universal worker (handles all order types)")
	}

	// Запускаем worker
	if err := worker.Start(ctx); err != nil {
		return fmt.Errorf("failed to start kitchen worker: %w", err)
	}

	// Ждем завершения
	worker.Wait()
	return nil
}

func runNotificationSubscriber(ctx context.Context, rabbitClient *rabbitmq.Client) error {
	// Создаем notification subscriber
	subscriber, err := notification.NewSubscriber(&notification.SubscriberConfig{
		RabbitClient: rabbitClient,
	})
	if err != nil {
		return fmt.Errorf("failed to create notification subscriber: %w", err)
	}

	log.Println("📢 Starting notification subscriber")

	// Запускаем subscriber
	if err := subscriber.Start(ctx); err != nil {
		return fmt.Errorf("failed to start notification subscriber: %w", err)
	}

	// Ждем завершения
	subscriber.Wait()
	return nil
}

func parseOrderTypes(orderTypesStr string) ([]models.OrderType, error) {
	if orderTypesStr == "" {
		return []models.OrderType{}, nil
	}

	types := strings.Split(orderTypesStr, ",")
	result := make([]models.OrderType, 0, len(types))

	for _, typeStr := range types {
		typeStr = strings.TrimSpace(typeStr)
		if typeStr == "" {
			continue
		}

		orderType, err := models.ValidateOrderType(typeStr)
		if err != nil {
			return nil, err
		}

		result = append(result, orderType)
	}

	return result, nil
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func maskPassword(dsn string) string {
	// Скрываем пароль в DSN для безопасного логирования
	if idx := strings.Index(dsn, ":"); idx != -1 {
		if idx2 := strings.Index(dsn[idx+1:], "@"); idx2 != -1 {
			return dsn[:idx+1] + "***" + dsn[idx+1+idx2:]
		}
	}
	return dsn
}
