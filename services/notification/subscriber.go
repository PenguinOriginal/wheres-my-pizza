package notification

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"wheres-my-pizza/internal/logger"
	"wheres-my-pizza/internal/models"
	"wheres-my-pizza/internal/rabbitmq"
)

type NotificationSubscriber struct {
	rabbitClient *rabbitmq.Client
	logger       *logger.Logger
	stopCh       chan struct{}
	shutdownOnce sync.Once
	wg           sync.WaitGroup
}

type SubscriberConfig struct {
	RabbitClient *rabbitmq.Client
}

func NewSubscriber(config *SubscriberConfig) (*NotificationSubscriber, error) {
	if config.RabbitClient == nil {
		return nil, fmt.Errorf("RabbitMQ client is required")
	}

	return &NotificationSubscriber{
		rabbitClient: config.RabbitClient,
		logger:       logger.NewLogger("notification-subscriber"),
		stopCh:       make(chan struct{}),
	}, nil
}

func (ns *NotificationSubscriber) Start(ctx context.Context) error {
	requestID := generateRequestID()

	ns.logger.Info(requestID, "service_started", "Notification subscriber service started")

	// Setup graceful shutdown
	ns.setupGracefulShutdown()

	// Start consuming notifications
	ns.wg.Add(1)
	go func() {
		defer ns.wg.Done()
		if err := ns.consumeNotifications(ctx, requestID); err != nil {
			ns.logger.Error(requestID, "notification_consumption_failed", "Failed to consume notifications", err)
		}
	}()

	return nil
}

func (ns *NotificationSubscriber) consumeNotifications(ctx context.Context, requestID string) error {
	channel := ns.rabbitClient.GetChannel()
	if channel == nil {
		return fmt.Errorf("RabbitMQ channel is not available")
	}

	// Ensure the queue exists and is bound to the fanout exchange
	queueName := "notifications_queue"

	// Start consuming messages
	messages, err := channel.Consume(
		queueName, // queue
		"",        // consumer
		false,     // auto-ack
		false,     // exclusive
		false,     // no-local
		false,     // no-wait
		nil,       // args
	)
	if err != nil {
		ns.logger.Error(requestID, "rabbitmq_connection_failed", "Failed to start consuming notifications", err)
		return err
	}

	ns.logger.Info(requestID, "notification_consumption_started", "Started consuming status update notifications")

	for {
		select {
		case <-ns.stopCh:
			ns.logger.Info(requestID, "notification_consumption_stopped", "Notification consumption stopped")
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-messages:
			if !ok {
				ns.logger.Info(requestID, "notification_channel_closed", "Notification channel closed")
				return nil
			}

			ns.processNotification(msg, requestID)
		}
	}
}

func (ns *NotificationSubscriber) processNotification(msg amqp.Delivery, requestID string) {
	// Parse the status update message
	var statusUpdate models.StatusUpdateMessage
	if err := statusUpdate.FromJSON(msg.Body); err != nil {
		ns.logger.Error(requestID, "notification_parsing_failed", "Failed to parse notification message", err)
		msg.Nack(false, false) // Don't requeue malformed messages
		return
	}

	// Log the notification details
	ns.logger.Debug(requestID, "notification_received",
		fmt.Sprintf("Received status update for order %s", statusUpdate.OrderNumber))

	// Display human-readable notification to console
	ns.displayNotification(&statusUpdate)

	// Acknowledge the message
	if err := msg.Ack(false); err != nil {
		ns.logger.Error(requestID, "notification_ack_failed", "Failed to acknowledge notification", err)
	}
}

func (ns *NotificationSubscriber) displayNotification(statusUpdate *models.StatusUpdateMessage) {
	// Create human-readable notification message
	var estimatedText string
	if statusUpdate.EstimatedCompletion != nil {
		estimatedText = fmt.Sprintf(" (estimated completion: %s)", statusUpdate.EstimatedCompletion.Format("15:04:05"))
	}

	notification := fmt.Sprintf("Notification for order %s: Status changed from '%s' to '%s' by %s%s.",
		statusUpdate.OrderNumber,
		statusUpdate.OldStatus,
		statusUpdate.NewStatus,
		statusUpdate.ChangedBy,
		estimatedText)

	// Print to stdout for console visibility
	fmt.Println(notification)
}

func (ns *NotificationSubscriber) setupGracefulShutdown() {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		ns.Shutdown()
	}()
}

func (ns *NotificationSubscriber) Shutdown() {
	ns.shutdownOnce.Do(func() {
		requestID := generateRequestID()
		ns.logger.Info(requestID, "graceful_shutdown_started", "Starting graceful shutdown")

		// Signal all goroutines to stop
		close(ns.stopCh)

		// Wait for all goroutines to finish
		ns.wg.Wait()

		ns.logger.Info(requestID, "graceful_shutdown_completed", "Graceful shutdown completed")
	})
}

func (ns *NotificationSubscriber) Wait() {
	ns.wg.Wait()
}

func generateRequestID() string {
	return fmt.Sprintf("notification-%d", getCurrentTimestamp())
}

func getCurrentTimestamp() int64 {
	return time.Now().UnixNano()
}
