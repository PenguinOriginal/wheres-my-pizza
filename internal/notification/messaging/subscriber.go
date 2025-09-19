package messaging

import (
	"context"
	"encoding/json"
	"fmt"

	"wheres-my-pizza/pkg/rabbitmq"

	"github.com/rabbitmq/amqp091-go"
)

// StatusSubscriber подписывается на уведомления об изменениях статуса заказов
type StatusSubscriber struct {
	messageChannel *amqp091.Channel
	subscriberQueue amqp091.Queue
}

// NewStatusSubscriber создает новый подписчик уведомлений о статусах
func NewStatusSubscriber(rabbitConnection *rabbitmq.RabbitMQ) (*StatusSubscriber, error) {
	ch := rabbitConnection.Channel()

	// Объявляем fanout exchange для получения всех уведомлений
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

	// Создаем временную эксклюзивную очередь для подписчика
	queue, err := ch.QueueDeclare(
		"",    // auto-generated name
		false, // durable (временная очередь)
		true,  // delete when unused
		true,  // exclusive (только для этого подключения)
		false, // no-wait
		nil,   // arguments
	)
	if err != nil {
		return nil, fmt.Errorf("failed to declare subscriber queue: %w", err)
	}

	// Привязываем очередь к fanout exchange для получения всех уведомлений
	err = ch.QueueBind(
		queue.Name,
		"",                     // routing key (не используется в fanout)
		"notifications_fanout",
		false, // no-wait
		nil,   // arguments
	)
	if err != nil {
		return nil, fmt.Errorf("failed to bind subscriber queue to notifications exchange: %w", err)
	}

	return &StatusSubscriber{
		messageChannel:  ch,
		subscriberQueue: queue,
	}, nil
}

// ListenForUpdates начинает прослушивание уведомлений о статусах заказов
func (s *StatusSubscriber) ListenForUpdates(ctx context.Context) (<-chan *StatusUpdateMessage, error) {
	// Регистрируем подписчика для получения сообщений
	deliveries, err := s.messageChannel.Consume(
		s.subscriberQueue.Name,
		"",    // consumer tag
		false, // auto-ack (требуем ручного подтверждения)
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,   // arguments
	)
	if err != nil {
		return nil, fmt.Errorf("failed to start listening for status updates: %w", err)
	}

	// Канал для передачи уведомлений о статусах
	statusUpdates := make(chan *StatusUpdateMessage, 100)

	// Горутина для обработки входящих уведомлений
	go func() {
		defer close(statusUpdates)
		for {
			select {
			case <-ctx.Done():
				return
			case delivery, ok := <-deliveries:
				if !ok {
					return
				}

				// Десериализуем JSON-уведомление
				var statusUpdate StatusUpdateMessage
				if err := json.Unmarshal(delivery.Body, &statusUpdate); err != nil {
					fmt.Printf("⚠️ Не удалось разобрать уведомление: %v\n", err)
					// Отклоняем некорректное сообщение без переочередления
					err := delivery.Nack(false, false)
					if err != nil {
						return
					}
					continue
				}

				// Сохраняем delivery tag для подтверждения
				statusUpdate.DeliveryTag = delivery.DeliveryTag
				statusUpdates <- &statusUpdate
			}
		}
	}()

	return statusUpdates, nil
}

// AckUpdate подтверждает получение и обработку уведомления
func (s *StatusSubscriber) AckUpdate(deliveryTag uint64) error {
	return s.messageChannel.Ack(deliveryTag, false)
}

// NackUpdate отклоняет уведомление с возможностью переочередления
func (s *StatusSubscriber) NackUpdate(deliveryTag uint64, requeue bool) error {
	return s.messageChannel.Nack(deliveryTag, false, requeue)
}

// CloseSubscriber закрывает подключение подписчика
func (s *StatusSubscriber) CloseSubscriber() error {
	return s.messageChannel.Close()
}