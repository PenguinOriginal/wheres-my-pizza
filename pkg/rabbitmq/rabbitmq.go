package rabbitmq

import (
	"context"
	"fmt"
	"time"

	"wheres-my-pizza/config"

	"github.com/rabbitmq/amqp091-go"
)

// RabbitMQ представляет собой клиент для взаимодействия с RabbitMQ сервером
type RabbitMQ struct {
	conn    *amqp091.Connection
	channel *amqp091.Channel
	config  config.RabbitMQConfig
}

// New создает новое подключение к RabbitMQ серверу с использованием параметров из конфигурации
func New(cfg config.RabbitMQConfig) (*RabbitMQ, error) {
	// Формируем строку подключения к RabbitMQ серверу
	url := fmt.Sprintf("amqp://%s:%s@%s:%d/",
		cfg.User,
		cfg.Password,
		cfg.Host,
		cfg.Port,
	)

	// Устанавливаем соединение с RabbitMQ сервером
	conn, err := amqp091.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to RabbitMQ: %w", err)
	}

	// Создаем канал для взаимодействия с RabbitMQ
	ch, err := conn.Channel()
	if err != nil {
		// Закрываем соединение в случае ошибки
		closeErr := conn.Close()
		if closeErr != nil {
			return nil, fmt.Errorf("failed to open channel: %w, failed to close connection: %v", err, closeErr)
		}
		return nil, fmt.Errorf("failed to open channel: %w", err)
	}

	// Устанавливаем параметры качества обслуживания (QoS)
	err = ch.Qos(
		1,
		0,
		false,
	)
	// В случае ошибки закрываем канал и соединение
	if err != nil {
		closeErr := ch.Close()
		if closeErr != nil {
			connCloseErr := conn.Close()
			if connCloseErr != nil {
				// Если не удалось закрыть канал и соединение, возвращаем обе ошибки
				return nil, fmt.Errorf("failed to set QoS: %w, failed to close channel: %v, failed to close connection: %v", err, closeErr, connCloseErr)
			}
			// Если не удалось закрыть только канал, возвращаем ошибку закрытия канала
			return nil, fmt.Errorf("failed to set QoS: %w, failed to close channel: %v", err, closeErr)
		}
		connCloseErr := conn.Close()
		if connCloseErr != nil {
			// Если не удалось закрыть соединение, возвращаем ошибку закрытия соединения
			return nil, fmt.Errorf("failed to set QoS: %w, failed to close connection: %v", err, connCloseErr)
		}
		// Возвращаем ошибку установки QoS
		return nil, fmt.Errorf("failed to set QoS: %w", err)
	}

	// Возвращаем новый экземпляр RabbitMQ клиента
	return &RabbitMQ{
		conn:    conn,
		channel: ch,
		config:  cfg,
	}, nil
}

// Channel возвращает текущий канал RabbitMQ
func (r *RabbitMQ) Channel() *amqp091.Channel {
	return r.channel
}

// Reconnect переподключается к RabbitMQ серверу, если текущее соединение закрыто или отсутствует
func (r *RabbitMQ) Reconnect() error {
	// Если соединение уже активно, ничего не делаем
	if r.conn != nil && !r.conn.IsClosed() {
		return nil
	}
	// Формируем строку подключения к RabbitMQ серверу
	url := fmt.Sprintf("amqp://%s:%s@%s:%d/",
		r.config.User,
		r.config.Password,
		r.config.Host,
		r.config.Port,
	)
	// Устанавливаем новое соединение с RabbitMQ сервером
	conn, err := amqp091.Dial(url)
	if err != nil {
		return fmt.Errorf("failed to reconnect to RabbitMQ: %w", err)
	}

	// Создаем новый канал
	ch, err := conn.Channel()
	if err != nil {
		closeErr := conn.Close()
		if closeErr != nil {
			return fmt.Errorf("failed to open channel: %w, failed to close connection: %v", err, closeErr)
		}
		return fmt.Errorf("failed to open channel: %w", err)
	}
	// Устанавливаем параметры качества обслуживания (QoS)
	err = ch.Qos(1, 0, false)
	if err != nil {
		closeErr := ch.Close()
		if closeErr != nil {
			connCloseErr := conn.Close()
			if connCloseErr != nil {
				return fmt.Errorf("failed to set QoS: %w, failed to close channel: %v, failed to close connection: %v", err, closeErr, connCloseErr)
			}
			return fmt.Errorf("failed to set QoS: %w, failed to close channel: %v", err, closeErr)
		}
		connCloseErr := conn.Close()
		if connCloseErr != nil {
			return fmt.Errorf("failed to set QoS: %w, failed to close connection: %v", err, connCloseErr)
		}
		return fmt.Errorf("failed to set QoS: %w", err)
	}
	// Закрываем старое соединение, если оно существует
	if r.conn != nil {
		closeErr := r.conn.Close()
		if closeErr != nil {
			return fmt.Errorf("failed to close old connection: %w", closeErr)
		}
	}

	r.conn = conn
	r.channel = ch

	return nil
}

func (r *RabbitMQ) Close() error {
	var errs []error
	// Закрываем канал и соединение, собирая возможные ошибки
	if r.channel != nil {
		if err := r.channel.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close channel: %w", err))
		}
	}
	// Закрываем соединение
	if r.conn != nil {
		if err := r.conn.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close connection: %w", err))
		}
	}

	// Если были ошибки, объединяем их в одну
	if len(errs) > 0 {
		return fmt.Errorf("close errors: %v", errs)
	}
	return nil
}

// Publish отправляет сообщение в указанный обменник с заданным routing key
func (r *RabbitMQ) Publish(ctx context.Context, exchange, routingKey string, body []byte) error {
	// Проверяем состояние соединения и канала, переподключаемся при необходимости
	if r.conn == nil || r.conn.IsClosed() || r.channel == nil {
		if err := r.Reconnect(); err != nil {
			return fmt.Errorf("failed to reconnect: %w", err)
		}
	}
	// Публикуем сообщение
	err := r.channel.PublishWithContext(ctx,
		exchange,
		routingKey,
		false,
		false,
		amqp091.Publishing{
			ContentType:  "application/json", // Тип контента сообщения
			Body:         body,               // Тело сообщения
			DeliveryMode: amqp091.Persistent, // Сообщение сохраняется на диск
			Timestamp:    time.Now(),         // Время отправки сообщения
		})

	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	return nil
}

// Consume начинает потребление сообщений из указанной очереди с заданным именем потребителя
func (r *RabbitMQ) Consume(ctx context.Context, queue, consumer string, autoAck bool) (<-chan amqp091.Delivery, error) {
	// Проверяем состояние соединения и канала, переподключаемся при необходимости
	if r.conn == nil || r.conn.IsClosed() || r.channel == nil {
		if err := r.Reconnect(); err != nil {
			return nil, fmt.Errorf("failed to reconnect: %w", err)
		}
	}
	// Начинаем потребление сообщений из очереди
	deliveries, err := r.channel.Consume(
		queue,    // Имя очереди
		consumer, // Имя потребителя
		autoAck,  // Автоматическое подтверждение сообщений
		false,    // Эксклюзивный доступ к очереди
		false,    // Не использовать локальное соединение
		false,    // Не ждать, если нет сообщений
		nil,      // Дополнительные аргументы
	)

	if err != nil {
		return nil, fmt.Errorf("failed to consume from queue %s: %w", queue, err)
	}

	return deliveries, nil
}
