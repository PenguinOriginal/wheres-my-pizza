package messaging

import (
	"context"
	"encoding/json"
	"fmt"

	"wheres-my-pizza/pkg/rabbitmq"

	"github.com/rabbitmq/amqp091-go"
)

// StatusNotifier отправляет уведомления об изменениях статуса заказов
type StatusNotifier struct {
	rabbitConnection *rabbitmq.RabbitMQ
}

// NewStatusNotifier создает новый отправитель уведомлений о статусах
func NewStatusNotifier(rabbitConnection *rabbitmq.RabbitMQ) (*StatusNotifier, error) {
	ch := rabbitConnection.Channel()

	// Объявляем fanout exchange для широковещательной рассылки уведомлений
	err := ch.ExchangeDeclare(
		"notifications_fanout",
		"fanout",
		true,  // durable
		false, // auto-delete
		false, // internal
		false, // no-wait
		nil,   // arguments
	)
	if err != nil {
		return nil, fmt.Errorf("failed to declare notifications fanout exchange: %w", err)
	}

	return &StatusNotifier{rabbitConnection: rabbitConnection}, nil
}

// SendStatusUpdate отправляет уведомление об изменении статуса заказа
func (n *StatusNotifier) SendStatusUpdate(ctx context.Context, statusUpdate *StatusUpdateMessage) error {
	// Сериализуем данные уведомления в JSON
	messageBody, err := json.Marshal(statusUpdate)
	if err != nil {
		return fmt.Errorf("failed to serialize status update message: %w", err)
	}

	// Публикуем уведомление в fanout exchange для всех подписчиков
	err = n.rabbitConnection.Channel().PublishWithContext(ctx,
		"notifications_fanout",
		"",    // routing key не используется в fanout
		false, // mandatory
		false, // immediate
		amqp091.Publishing{
			ContentType:  "application/json",
			Body:         messageBody,
			DeliveryMode: amqp091.Persistent, // Персистентные сообщения
			Headers: amqp091.Table{
				"notification_type": "order_status_change",
				"order_number":      statusUpdate.OrderNumber,
			},
		})
	if err != nil {
		return fmt.Errorf("failed to broadcast status update notification: %w", err)
	}

	return nil
}