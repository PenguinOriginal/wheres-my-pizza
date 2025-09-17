package main

import (
	"log"
	"wheres-my-pizza/internal/config"
	"wheres-my-pizza/internal/database"
	"wheres-my-pizza/internal/rabbitmq"
)

func main() {
	// Загружаем конфигурацию
	cfg := config.Load()

	// --- Подключение к Postgres ---
	db, err := database.NewConnection(cfg.Postgres.DSN())
	if err != nil {
		log.Fatalf("❌ Failed to connect to Postgres: %v", err)
	}
	defer db.Close()
	log.Println("✅ Connected to Postgres")

	// --- Подключение к RabbitMQ ---
	rabbitClient := rabbitmq.NewClient(cfg.RabbitMQ.URL())
	if err := rabbitClient.Connect(); err != nil {
		log.Fatalf("❌ Failed to connect to RabbitMQ: %v", err)
	}
	defer rabbitClient.Close()
	log.Println("✅ Connected to RabbitMQ")

	// Если дошли до сюда — всё ок
	log.Println("🎉 All systems are up and running!")
}
