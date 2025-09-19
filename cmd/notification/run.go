package notification

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"wheres-my-pizza/internal/notification/infrastructure/rmq"
	"wheres-my-pizza/pkg/logger"
	"wheres-my-pizza/pkg/rabbitmq"
)

func Run(ctx context.Context, rabbitmqClient *rabbitmq.RabbitMQ, rid string) {
	consumer, err := rmq.NewNotificationConsumer(rabbitmqClient)
	if err != nil {
		logger.Log(logger.ERROR, "notification-subscriber", "consumer_init_failed", "failed to initialize consumer", rid, nil, err)
		return
	}
	defer func() {
		if err := consumer.Close(); err != nil {
			logger.Log(logger.ERROR, "notification-subscriber", "consumer_close_failed", "failed to close consumer", rid, nil, err)
		}
	}()

	logger.Log(logger.INFO, "notification-subscriber", "service_started", "Notification subscriber started", rid, nil, nil)

	messages, err := consumer.Consume(ctx)
	if err != nil {
		logger.Log(logger.ERROR, "notification-subscriber", "consume_failed", "failed to start consuming messages", rid, nil, err)
		return
	}

	var wg sync.WaitGroup
	var activeMessages int64

	for {
		select {
		case <-ctx.Done():
			logger.Log(logger.INFO, "notification-subscriber", "shutdown_initiated", "received termination signal", rid, nil, nil)

			// Wait for active messages to complete processing
			currentActive := atomic.LoadInt64(&activeMessages)
			if currentActive > 0 {
				logger.Log(logger.INFO, "notification-subscriber", "waiting_messages", fmt.Sprintf("waiting for %d active messages to complete", currentActive), rid, nil, nil)
				done := make(chan struct{})
				go func() {
					wg.Wait()
					close(done)
				}()

				select {
				case <-done:
					logger.Log(logger.INFO, "notification-subscriber", "messages_completed", "all active messages processed", rid, nil, nil)
				case <-time.After(5 * time.Second):
					logger.Log(logger.WARNING, "notification-subscriber", "shutdown_timeout", "timeout waiting for messages, forcing shutdown", rid, nil, nil)
				}
			}

			logger.Log(logger.INFO, "notification-subscriber", "shutdown_completed", "notification subscriber shutdown completed", rid, nil, nil)
			return
		case msg, ok := <-messages:
			if !ok {
				logger.Log(logger.INFO, "notification-subscriber", "channel_closed", "message channel closed", rid, nil, nil)
				return
			}

			atomic.AddInt64(&activeMessages, 1)
			wg.Add(1)
			go func(msg *rmq.StatusUpdateMessage) {
				defer func() {
					atomic.AddInt64(&activeMessages, -1)
					wg.Done()
				}()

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
			}(msg)
		}
	}
}
