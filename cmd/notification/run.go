package notification

import (
	"context"
	"fmt"
	"time"

	"wheres-my-pizza/internal/notification/messaging"
	"wheres-my-pizza/pkg/logger"
	"wheres-my-pizza/pkg/rabbitmq"
)

func Run(ctx context.Context, rabbitmqClient *rabbitmq.RabbitMQ, rid string) {
	// Создаем подписчик уведомлений о статусах заказов
	statusSubscriber, err := messaging.NewStatusSubscriber(rabbitmqClient)
	if err != nil {
		logger.Log(logger.ERROR, "notification-subscriber", "subscriber_init_failed", "failed to initialize status subscriber", rid, nil, err)
		return
	}

	logger.Log(logger.INFO, "notification-subscriber", "service_started", "Status notification subscriber started", rid, nil, nil)

	// Запускаем прослушивание уведомлений
	statusUpdates, err := statusSubscriber.ListenForUpdates(ctx)
	if err != nil {
		logger.Log(logger.ERROR, "notification-subscriber", "listen_failed", "failed to start listening for status updates", rid, nil, err)
		return
	}

	for {
		select {
		case <-ctx.Done():
			logger.Log(logger.INFO, "notification-subscriber", "shutdown_initiated", "received termination signal", rid, nil, nil)
			return
		case msg, ok := <-messages:
			if !ok {
				return
			}

			requestID := fmt.Sprintf("notif-%d", time.Now().UnixNano())
			logger.Log(logger.DEBUG, "notification-subscriber", "notification_received", "received status update", requestID,
				map[string]interface{}{
					"order_number": msg.OrderNumber,
					"new_status":   msg.NewStatus,
				}, nil)

			fmt.Printf("Notification for order %s: Status changed from '%s' to '%s' by %s. Estimated completion: %s\n",
				msg.OrderNumber, msg.OldStatus, msg.NewStatus, msg.ChangedBy, msg.EstimatedCompletion.Format(time.RFC3339))

			if err := consumer.Ack(msg.DeliveryTag); err != nil {
				logger.Log(logger.ERROR, "notification-subscriber", "ack_failed", "failed to ack message", requestID, nil, err)
			}
		}
	}
}
