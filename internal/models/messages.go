// OrderMessage, StatusUpdateMessage и другие структуры сообщений
package models

import (
	"encoding/json"
	"time"
)

// OrderMessage represents the message published to RabbitMQ when a new order is created
type OrderMessage struct {
	OrderNumber     string             `json:"order_number"`
	CustomerName    string             `json:"customer_name"`
	OrderType       string             `json:"order_type"`
	TableNumber     *int               `json:"table_number"`
	DeliveryAddress *string            `json:"delivery_address"`
	Items           []OrderMessageItem `json:"items"`
	TotalAmount     float64            `json:"total_amount"`
	Priority        int                `json:"priority"`
}

// OrderMessageItem represents an item in the order message
type OrderMessageItem struct {
	Name     string  `json:"name"`
	Quantity int     `json:"quantity"`
	Price    float64 `json:"price"`
}

// StatusUpdateMessage represents the message published when order status changes
type StatusUpdateMessage struct {
	OrderNumber         string     `json:"order_number"`
	OldStatus           string     `json:"old_status"`
	NewStatus           string     `json:"new_status"`
	ChangedBy           string     `json:"changed_by"`
	Timestamp           time.Time  `json:"timestamp"`
	EstimatedCompletion *time.Time `json:"estimated_completion,omitempty"`
}

// HeartbeatMessage represents a worker heartbeat message
type HeartbeatMessage struct {
	WorkerName string    `json:"worker_name"`
	Status     string    `json:"status"`
	Timestamp  time.Time `json:"timestamp"`
}

// ErrorMessage represents an error message for dead letter queue
type ErrorMessage struct {
	OriginalMessage json.RawMessage `json:"original_message"`
	Error           string          `json:"error"`
	Timestamp       time.Time       `json:"timestamp"`
	Service         string          `json:"service"`
	RetryCount      int             `json:"retry_count"`
}

// QueueNames contains all the queue names used in the system
type QueueNames struct {
	KitchenQueue         string
	KitchenDineInQueue   string
	KitchenTakeoutQueue  string
	KitchenDeliveryQueue string
	NotificationsQueue   string
	DeadLetterQueue      string
}

// ExchangeNames contains all the exchange names used in the system
type ExchangeNames struct {
	OrdersTopic         string
	NotificationsFanout string
	DeadLetter          string
}

// RoutingKeys contains all the routing keys used in the system
type RoutingKeys struct {
	Kitchen         string
	KitchenDineIn   string
	KitchenTakeout  string
	KitchenDelivery string
}

// DefaultQueueNames returns the default queue names
func DefaultQueueNames() QueueNames {
	return QueueNames{
		KitchenQueue:         "kitchen_queue",
		KitchenDineInQueue:   "kitchen_dine_in_queue",
		KitchenTakeoutQueue:  "kitchen_takeout_queue",
		KitchenDeliveryQueue: "kitchen_delivery_queue",
		NotificationsQueue:   "notifications_queue",
		DeadLetterQueue:      "dead_letter_queue",
	}
}

// DefaultExchangeNames returns the default exchange names
func DefaultExchangeNames() ExchangeNames {
	return ExchangeNames{
		OrdersTopic:         "orders_topic",
		NotificationsFanout: "notifications_fanout",
		DeadLetter:          "dead_letter_exchange",
	}
}

// DefaultRoutingKeys returns the default routing keys
func DefaultRoutingKeys() RoutingKeys {
	return RoutingKeys{
		Kitchen:         "kitchen",
		KitchenDineIn:   "kitchen.dine_in",
		KitchenTakeout:  "kitchen.takeout",
		KitchenDelivery: "kitchen.delivery",
	}
}

// GenerateRoutingKey generates a routing key for an order
func GenerateRoutingKey(orderType OrderType, priority int) string {
	return "kitchen." + string(orderType) + "." + string(rune('0'+priority))
}

// ToJSON converts a message to JSON bytes
func (om *OrderMessage) ToJSON() ([]byte, error) {
	return json.Marshal(om)
}

// ToJSON converts a status update message to JSON bytes
func (sum *StatusUpdateMessage) ToJSON() ([]byte, error) {
	return json.Marshal(sum)
}

// ToJSON converts a heartbeat message to JSON bytes
func (hm *HeartbeatMessage) ToJSON() ([]byte, error) {
	return json.Marshal(hm)
}

// ToJSON converts an error message to JSON bytes
func (em *ErrorMessage) ToJSON() ([]byte, error) {
	return json.Marshal(em)
}

// FromJSON parses JSON bytes into OrderMessage
func (om *OrderMessage) FromJSON(data []byte) error {
	return json.Unmarshal(data, om)
}

// FromJSON parses JSON bytes into StatusUpdateMessage
func (sum *StatusUpdateMessage) FromJSON(data []byte) error {
	return json.Unmarshal(data, sum)
}

// FromJSON parses JSON bytes into HeartbeatMessage
func (hm *HeartbeatMessage) FromJSON(data []byte) error {
	return json.Unmarshal(data, hm)
}

// FromJSON parses JSON bytes into ErrorMessage
func (em *ErrorMessage) FromJSON(data []byte) error {
	return json.Unmarshal(data, em)
}

// CreateOrderMessageFromRequest creates an OrderMessage from CreateOrderRequest
func CreateOrderMessageFromRequest(req *CreateOrderRequest, orderNumber string, priority int) *OrderMessage {
	items := make([]OrderMessageItem, len(req.Items))
	for i, item := range req.Items {
		items[i] = OrderMessageItem{
			Name:     item.Name,
			Quantity: item.Quantity,
			Price:    item.Price,
		}
	}

	return &OrderMessage{
		OrderNumber:     orderNumber,
		CustomerName:    req.CustomerName,
		OrderType:       req.OrderType,
		TableNumber:     req.TableNumber,
		DeliveryAddress: req.DeliveryAddress,
		Items:           items,
		TotalAmount:     calculateTotal(req.Items),
		Priority:        priority,
	}
}

// calculateTotal calculates the total amount from items
func calculateTotal(items []CreateOrderItem) float64 {
	total := 0.0
	for _, item := range items {
		total += item.Price * float64(item.Quantity)
	}
	return total
}
