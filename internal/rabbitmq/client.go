package rabbitmq

import (
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Client struct {
	connection *amqp.Connection
	channel    *amqp.Channel
	url        string
	logger     *log.Logger
}

func NewClient(url string) *Client {
	return &Client{
		url:    url,
		logger: log.New(log.Writer(), "[RabbitMQ] ", log.LstdFlags),
	}
}

func (c *Client) Connect() error {
	var err error

	// Подключение с retry логикой
	for i := 0; i < 5; i++ {
		c.connection, err = amqp.Dial(c.url)
		if err == nil {
			break
		}
		c.logger.Printf("Failed to connect to RabbitMQ, attempt %d/5: %v", i+1, err)
		time.Sleep(time.Duration(i+1) * time.Second)
	}

	if err != nil {
		return fmt.Errorf("failed to connect to RabbitMQ after 5 attempts: %w", err)
	}

	c.channel, err = c.connection.Channel()
	if err != nil {
		c.connection.Close()
		return fmt.Errorf("failed to open channel: %w", err)
	}

	// Создание exchanges и queues
	if err := c.setupInfrastructure(); err != nil {
		c.Close()
		return fmt.Errorf("failed to setup infrastructure: %w", err)
	}

	c.logger.Println("Connected to RabbitMQ successfully")
	return nil
}

func (c *Client) setupInfrastructure() error {
	// Создать orders_topic exchange
	if err := c.channel.ExchangeDeclare(
		"orders_topic", // name
		"topic",        // type
		true,           // durable
		false,          // auto-delete
		false,          // internal
		false,          // no-wait
		nil,            // arguments
	); err != nil {
		return fmt.Errorf("failed to declare orders_topic exchange: %w", err)
	}

	// Создать notifications_fanout exchange
	if err := c.channel.ExchangeDeclare(
		"notifications_fanout", // name
		"fanout",               // type
		true,                   // durable
		false,                  // auto-delete
		false,                  // internal
		false,                  // no-wait
		nil,                    // arguments
	); err != nil {
		return fmt.Errorf("failed to declare notifications_fanout exchange: %w", err)
	}

	// Создать kitchen queues
	queues := []string{
		"kitchen_queue",
		"kitchen_dine_in_queue",
		"kitchen_takeout_queue",
		"kitchen_delivery_queue",
	}

	for _, queueName := range queues {
		if _, err := c.channel.QueueDeclare(
			queueName, // name
			true,      // durable
			false,     // delete when unused
			false,     // exclusive
			false,     // no-wait
			nil,       // arguments
		); err != nil {
			return fmt.Errorf("failed to declare queue %s: %w", queueName, err)
		}
	}

	// Привязка kitchen queues к orders_topic
	bindings := map[string]string{
		"kitchen_queue":          "kitchen.*.*",
		"kitchen_dine_in_queue":  "kitchen.dine_in.*",
		"kitchen_takeout_queue":  "kitchen.takeout.*",
		"kitchen_delivery_queue": "kitchen.delivery.*",
	}

	for queue, routingKey := range bindings {
		if err := c.channel.QueueBind(
			queue,          // queue name
			routingKey,     // routing key
			"orders_topic", // exchange
			false,          // no-wait
			nil,            // arguments
		); err != nil {
			return fmt.Errorf("failed to bind queue %s: %w", queue, err)
		}
	}

	// Создать notifications queue
	if _, err := c.channel.QueueDeclare(
		"notifications_queue", // name
		true,                  // durable
		false,                 // delete when unused
		false,                 // exclusive
		false,                 // no-wait
		nil,                   // arguments
	); err != nil {
		return fmt.Errorf("failed to declare notifications_queue: %w", err)
	}

	// Привязать notifications queue к fanout exchange
	if err := c.channel.QueueBind(
		"notifications_queue",  // queue name
		"",                     // routing key (не нужен для fanout)
		"notifications_fanout", // exchange
		false,                  // no-wait
		nil,                    // arguments
	); err != nil {
		return fmt.Errorf("failed to bind notifications_queue: %w", err)
	}

	return nil
}

func (c *Client) GetChannel() *amqp.Channel {
	return c.channel
}

func (c *Client) Close() error {
	if c.channel != nil {
		c.channel.Close()
	}
	if c.connection != nil {
		c.connection.Close()
	}
	return nil
}

// Reconnect пытается переподключиться
func (c *Client) Reconnect() error {
	c.Close()
	return c.Connect()
}

// IsConnected проверяет состояние соединения
func (c *Client) IsConnected() bool {
	return c.connection != nil && !c.connection.IsClosed()
}
