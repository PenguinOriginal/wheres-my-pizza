// Парсит флаг --mode и направляет к соответствующему сервису
// Обрабатывает сигналы graceful shutdown (SIGINT/SIGTERM)
// Инициализирует общие компоненты (конфиг, логгер, БД)
package main

import (
	"fmt"
	"wheres-my-pizza/internal/config"
)

func main() {
	cfg := config.Load()

	fmt.Println("Postgres DSN:", cfg.Postgres.DSN())
	fmt.Println("RabbitMQ URL:", cfg.RabbitMQ.URL())
}
