package config

import (
	"fmt"
	"os"
	"strings"
)

// Config хранит всё приложение конфигурации
type Config struct {
	Postgres PostgresConfig
	RabbitMQ RabbitMQConfig
}

// PostgresConfig хранит настройки БД
type PostgresConfig struct {
	User string
	Pass string
	DB   string
	Host string
	Port string
}

// RabbitMQConfig хранит настройки RabbitMQ
type RabbitMQConfig struct {
	User string
	Pass string
	Host string
	Port string
}

// Load загружает конфигурацию из файлов и переменных окружения
func Load() *Config {
	// Загружаем .env файл если существует
	loadEnvFile()

	return &Config{
		Postgres: PostgresConfig{
			User: getEnvOrDefault("POSTGRES_USER", "restaurant_user"),
			Pass: getEnvOrDefault("POSTGRES_PASSWORD", "restaurant_pass"),
			DB:   getEnvOrDefault("POSTGRES_DB", "restaurant_db"),
			Host: getEnvOrDefault("POSTGRES_HOST", "localhost"),
			Port: getEnvOrDefault("POSTGRES_PORT", "5432"),
		},
		RabbitMQ: RabbitMQConfig{
			User: getEnvOrDefault("RABBITMQ_USER", "guest"),
			Pass: getEnvOrDefault("RABBITMQ_PASSWORD", "guest"),
			Host: getEnvOrDefault("RABBITMQ_HOST", "localhost"),
			Port: getEnvOrDefault("RABBITMQ_PORT", "5672"),
		},
	}
}

// getEnvOrDefault возвращает значение переменной окружения или значение по умолчанию
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// loadEnvFile загружает переменные окружения из .env файла
func loadEnvFile() {
	envFiles := []string{".env.local", ".env"}

	for _, envFile := range envFiles {
		if _, err := os.Stat(envFile); err == nil {
			loadSingleEnvFile(envFile)
			break
		}
	}
}

// loadSingleEnvFile загружает один .env файл
func loadSingleEnvFile(filename string) {
	content, err := os.ReadFile(filename)
	if err != nil {
		return
	}

	lines := strings.Split(string(content), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])

			// Устанавливаем переменную окружения только если она еще не установлена
			if os.Getenv(key) == "" {
				os.Setenv(key, value)
			}
		}
	}
}

// DSN для Postgres
func (p PostgresConfig) DSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=disable",
		p.User, p.Pass, p.Host, p.Port, p.DB,
	)
}

// URL для RabbitMQ
func (r RabbitMQConfig) URL() string {
	return fmt.Sprintf(
		"amqp://%s:%s@%s:%s/",
		r.User, r.Pass, r.Host, r.Port,
	)
}
