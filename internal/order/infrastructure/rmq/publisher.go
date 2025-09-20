package rmq

import (
	"context"
	"encoding/json"
	"fmt"

	"wheres-my-pizza/internal/order/model"
	"wheres-my-pizza/pkg/rabbitmq"

	"github.com/rabbitmq/amqp091-go"
)

type OrderPublisher struct {
	rabbitmq *rabbitmq.RabbitMQ
}

func NewOrderPublisher(rabbitmq *rabbitmq.RabbitMQ) (*OrderPublisher, error) {
	// Убедимся, что канал и обмен созданы
	ch := rabbitmq.Channel()

	// Создаем обмен, если он не существует
	err := ch.ExchangeDeclare(
		"orders_topic", // name
		"topic",        // type
		true,           // durable
		false,          // auto-deleted
		false,          // internal
		false,          // no-wait
		nil,            // arguments
	)
	if err != nil {
		return nil, fmt.Errorf("failed to declare exchange: %w", err)
	}

	return &OrderPublisher{rabbitmq: rabbitmq}, nil
}

func (p *OrderPublisher) PublishCreatedOrder(ctx context.Context, order *model.Order) error {
	message := OrderMessage{
		OrderNumber:     order.Number,
		CustomerName:    order.CustomerName,
		OrderType:       string(order.Type),
		TableNumber:     order.TableNumber,
		DeliveryAddress: order.DeliveryAddress,
		Items:           order.Items,
		TotalAmount:     order.TotalAmount,
		Priority:        order.Priority,
	}

	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal order message: %w", err)
	}

	// Маршрутизационный ключ в формате kitchen.<order_type>.<priority>
	routingKey := fmt.Sprintf("kitchen.%s.%d", order.Type, order.Priority)

	// Публикуем сообщение
	err = p.rabbitmq.Channel().PublishWithContext(ctx,
		"orders_topic",
		routingKey,
		false,
		false,
		amqp091.Publishing{
			ContentType:  "application/json",
			Body:         body,
			DeliveryMode: amqp091.Persistent,
			Priority:     uint8(order.Priority),
		})
	if err != nil {
		return fmt.Errorf("failed to publish order: %w", err)
	}

	return nil
}
