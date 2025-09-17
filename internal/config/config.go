package config

import (
	"fmt"
	"os"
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

// Load загружает конфигурацию из env
func Load() *Config {
	return &Config{
		Postgres: PostgresConfig{
			User: os.Getenv("POSTGRES_USER"),
			Pass: os.Getenv("POSTGRES_PASSWORD"),
			DB:   os.Getenv("POSTGRES_DB"),
			Host: os.Getenv("POSTGRES_HOST"),
			Port: os.Getenv("POSTGRES_PORT"),
		},
		RabbitMQ: RabbitMQConfig{
			User: os.Getenv("RABBITMQ_USER"),
			Pass: os.Getenv("RABBITMQ_PASSWORD"),
			Host: os.Getenv("RABBITMQ_HOST"),
			Port: os.Getenv("RABBITMQ_PORT"),
		},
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
