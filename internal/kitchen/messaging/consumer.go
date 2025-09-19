package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"wheres-my-pizza/pkg/rabbitmq"

	"github.com/rabbitmq/amqp091-go"
)

// OrderConsumer обрабатывает входящие заказы из RabbitMQ для кухни
type OrderConsumer struct {
	messageChannel *amqp091.Channel
	kitchenQueue   amqp091.Queue
}

// NewOrderConsumer создает новый потребитель заказов для кухни
func NewOrderConsumer(rabbitmq *rabbitmq.RabbitMQ, prefetchLimit int, orderTypes []string) (*OrderConsumer, error) {
	ch := rabbitmq.Channel()

	// Устанавливаем лимит предзагрузки сообщений для оптимизации производительности
	err := ch.Qos(
		prefetchLimit,
		0,
		false,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to configure message prefetch limit: %w", err)
	}

	// Объявляем топиковый exchange для маршрутизации заказов
	err = ch.ExchangeDeclare(
		"orders_topic",
		"topic",
		true,  // durable
		false, // auto-delete
		false, // internal
		false, // no-wait
		nil,   // arguments
	)
	if err != nil {
		return nil, fmt.Errorf("failed to declare orders topic exchange: %w", err)
	}

	// Определяем имя очереди на основе специализации работника
	queueName := "kitchen_queue"
	if len(orderTypes) > 0 {
		queueName = "kitchen_queue_" + strings.Join(orderTypes, "_")
	}

	// Создаем персистентную очередь для обработки заказов
	queue, err := ch.QueueDeclare(
		queueName,
		true,  // durable
		false, // delete when unused
		false, // exclusive
		false, // no-wait
		nil,   // arguments
	)
	if err != nil {
		return nil, fmt.Errorf("failed to declare kitchen queue: %w", err)
	}

	// Привязываем очередь к exchange с соответствующими routing keys
	if len(orderTypes) > 0 {
		// Специализированный работник - обрабатываем только определенные типы заказов
		for _, orderType := range orderTypes {
			routingKey := "kitchen." + orderType + ".*"
			err = ch.QueueBind(
				queue.Name,
				routingKey,
				"orders_topic",
				false, // no-wait
				nil,   // arguments
			)
			if err != nil {
				return nil, fmt.Errorf("failed to bind kitchen queue for order type %s: %w", orderType, err)
			}
		}
	} else {
		// Универсальный работник - обрабатываем все типы заказов
		err = ch.QueueBind(
			queue.Name,
			"kitchen.*.*",
			"orders_topic",
			false,
			nil,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to bind universal kitchen queue: %w", err)
		}
	}

	return &OrderConsumer{
		messageChannel: ch,
		kitchenQueue:   queue,
	}, nil
}

// ConsumeKitchenOrders начинает получение заказов для обработки на кухне
func (c *OrderConsumer) ConsumeKitchenOrders(ctx context.Context) (<-chan *OrderMessage, error) {
	// Регистрируем потребителя сообщений
	deliveries, err := c.messageChannel.Consume(
		c.kitchenQueue.Name,
		"",    // consumer tag
		false, // auto-ack (требуем ручного подтверждения)
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,   // arguments
	)
	if err != nil {
		return nil, fmt.Errorf("failed to start consuming kitchen orders: %w", err)
	}

	// Канал для передачи обработанных сообщений заказов
	orderMessages := make(chan *OrderMessage, 100)

	// Горутина для обработки входящих сообщений
	go func() {
		defer close(orderMessages)
		for {
			select {
			case <-ctx.Done():
				return
			case delivery, ok := <-deliveries:
				if !ok {
					return
				}

				// Десериализуем JSON-сообщение заказа
				var orderMsg OrderMessage
				if err := json.Unmarshal(delivery.Body, &orderMsg); err != nil {
					// Отклоняем некорректное сообщение без переочередления
					err := delivery.Nack(false, false)
					if err != nil {
						return
					}
					continue
				}

				// Сохраняем delivery tag для последующего подтверждения
				orderMsg.DeliveryTag = delivery.DeliveryTag
				orderMessages <- &orderMsg
			}
		}
	}()

	return orderMessages, nil
}

// AckOrderMessage подтверждает успешную обработку заказа
func (c *OrderConsumer) AckOrderMessage(deliveryTag uint64) error {
	return c.messageChannel.Ack(deliveryTag, false)
}

// NackOrderMessage отклоняет сообщение заказа с возможностью переочередления
func (c *OrderConsumer) NackOrderMessage(deliveryTag uint64, requeue bool) error {
	return c.messageChannel.Nack(deliveryTag, false, requeue)
}