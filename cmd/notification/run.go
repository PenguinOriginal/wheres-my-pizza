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

	// Основной цикл обработки уведомлений о статусах
	for {
		select {
		case <-ctx.Done():
			logger.Log(logger.INFO, "notification-subscriber", "shutdown_initiated", "received termination signal", rid, nil, nil)
			return
		case statusUpdate, ok := <-statusUpdates:
			if !ok {
				return
			}

			// Генерируем уникальный ID для отслеживания обработки уведомления
			notificationID := fmt.Sprintf("notif-%d", time.Now().UnixNano())
			logger.Log(logger.DEBUG, "notification-subscriber", "status_update_received", "received order status update", notificationID,
				map[string]interface{}{
					"order_number": statusUpdate.OrderNumber,
					"new_status":   statusUpdate.NewStatus,
					"changed_by":   statusUpdate.ChangedBy,
				}, nil)

			// Выводим человекочитаемое уведомление в консоль
			fmt.Printf("🔔 Уведомление: заказ %s изменил статус с '%s' на '%s' (обработчик: %s). Время завершения: %s\n",
				statusUpdate.OrderNumber, statusUpdate.OldStatus, statusUpdate.NewStatus, statusUpdate.ChangedBy,
				statusUpdate.EstimatedCompletion.Format("15:04:05"))

			// Подтверждаем получение уведомления
			if err := statusSubscriber.AckUpdate(statusUpdate.DeliveryTag); err != nil {
				logger.Log(logger.ERROR, "notification-subscriber", "ack_failed", "failed to acknowledge status update", notificationID, nil, err)
			}
		}
	}
}
