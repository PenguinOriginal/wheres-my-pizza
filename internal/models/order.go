// Order, OrderItem structs and related methods
// Методы валидации данных заказа
package models

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"time"
)

// OrderStatus represents the status of an order
type OrderStatus string

const (
	OrderStatusReceived  OrderStatus = "received"
	OrderStatusCooking   OrderStatus = "cooking"
	OrderStatusReady     OrderStatus = "ready"
	OrderStatusCompleted OrderStatus = "completed"
	OrderStatusCancelled OrderStatus = "cancelled"
)

// OrderType represents the type of order
type OrderType string

const (
	OrderTypeDineIn   OrderType = "dine_in"
	OrderTypeTakeout  OrderType = "takeout"
	OrderTypeDelivery OrderType = "delivery"
)

// Order represents the main order record
type Order struct {
	ID              int         `json:"id" db:"id"`
	CreatedAt       time.Time   `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at" db:"updated_at"`
	Number          string      `json:"number" db:"number"`
	CustomerName    string      `json:"customer_name" db:"customer_name"`
	Type            OrderType   `json:"type" db:"type"`
	TableNumber     *int        `json:"table_number,omitempty" db:"table_number"`
	DeliveryAddress *string     `json:"delivery_address,omitempty" db:"delivery_address"`
	TotalAmount     float64     `json:"total_amount" db:"total_amount"`
	Priority        int         `json:"priority" db:"priority"`
	Status          OrderStatus `json:"status" db:"status"`
	ProcessedBy     *string     `json:"processed_by,omitempty" db:"processed_by"`
	CompletedAt     *time.Time  `json:"completed_at,omitempty" db:"completed_at"`
}

// OrderItem represents an individual item in an order
type OrderItem struct {
	ID        int       `json:"id" db:"id"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	OrderID   int       `json:"order_id" db:"order_id"`
	Name      string    `json:"name" db:"name"`
	Quantity  int       `json:"quantity" db:"quantity"`
	Price     float64   `json:"price" db:"price"`
}

// OrderStatusLog represents an audit trail entry for order status changes
type OrderStatusLog struct {
	ID        int         `json:"id" db:"id"`
	CreatedAt time.Time   `json:"created_at" db:"created_at"`
	OrderID   int         `json:"order_id" db:"order_id"`
	Status    OrderStatus `json:"status" db:"status"`
	ChangedBy string      `json:"changed_by" db:"changed_by"`
	ChangedAt time.Time   `json:"changed_at" db:"changed_at"`
	Notes     *string     `json:"notes,omitempty" db:"notes"`
}

// CreateOrderRequest represents the API request to create a new order
type CreateOrderRequest struct {
	CustomerName    string            `json:"customer_name"`
	OrderType       string            `json:"order_type"`
	TableNumber     *int              `json:"table_number,omitempty"`
	DeliveryAddress *string           `json:"delivery_address,omitempty"`
	Items           []CreateOrderItem `json:"items"`
}

// CreateOrderItem represents an item in the create order request
type CreateOrderItem struct {
	Name     string  `json:"name"`
	Quantity int     `json:"quantity"`
	Price    float64 `json:"price"`
}

// CreateOrderResponse represents the API response after creating an order
type CreateOrderResponse struct {
	OrderNumber string  `json:"order_number"`
	Status      string  `json:"status"`
	TotalAmount float64 `json:"total_amount"`
}

// OrderStatusResponse represents the API response for order status
type OrderStatusResponse struct {
	OrderNumber         string     `json:"order_number"`
	CurrentStatus       string     `json:"current_status"`
	UpdatedAt           time.Time  `json:"updated_at"`
	EstimatedCompletion *time.Time `json:"estimated_completion,omitempty"`
	ProcessedBy         *string    `json:"processed_by,omitempty"`
}

// OrderHistoryItem represents a single entry in order history
type OrderHistoryItem struct {
	Status    string    `json:"status"`
	Timestamp time.Time `json:"timestamp"`
	ChangedBy string    `json:"changed_by"`
}

// OrderHistoryResponse represents the API response for order history
type OrderHistoryResponse []OrderHistoryItem

// ValidOrderTypes returns all valid order types
func ValidOrderTypes() []OrderType {
	return []OrderType{OrderTypeDineIn, OrderTypeTakeout, OrderTypeDelivery}
}

// ValidOrderStatuses returns all valid order statuses
func ValidOrderStatuses() []OrderStatus {
	return []OrderStatus{OrderStatusReceived, OrderStatusCooking, OrderStatusReady, OrderStatusCompleted, OrderStatusCancelled}
}

// IsValid checks if the order type is valid
func (ot OrderType) IsValid() bool {
	for _, valid := range ValidOrderTypes() {
		if ot == valid {
			return true
		}
	}
	return false
}

// IsValid checks if the order status is valid
func (os OrderStatus) IsValid() bool {
	for _, valid := range ValidOrderStatuses() {
		if os == valid {
			return true
		}
	}
	return false
}

// String returns the string representation of OrderType
func (ot OrderType) String() string {
	return string(ot)
}

// String returns the string representation of OrderStatus
func (os OrderStatus) String() string {
	return string(os)
}

// Value implements the driver.Valuer interface for OrderType
func (ot OrderType) Value() (driver.Value, error) {
	return string(ot), nil
}

// Scan implements the sql.Scanner interface for OrderType
func (ot *OrderType) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	switch s := value.(type) {
	case string:
		*ot = OrderType(s)
	case []byte:
		*ot = OrderType(s)
	default:
		return fmt.Errorf("cannot scan %T into OrderType", value)
	}
	return nil
}

// Value implements the driver.Valuer interface for OrderStatus
func (os OrderStatus) Value() (driver.Value, error) {
	return string(os), nil
}

// Scan implements the sql.Scanner interface for OrderStatus
func (os *OrderStatus) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	switch s := value.(type) {
	case string:
		*os = OrderStatus(s)
	case []byte:
		*os = OrderStatus(s)
	default:
		return fmt.Errorf("cannot scan %T into OrderStatus", value)
	}
	return nil
}

// CalculatePriority calculates order priority based on total amount
func CalculatePriority(totalAmount float64) int {
	if totalAmount > 100.0 {
		return 10
	}
	if totalAmount >= 50.0 {
		return 5
	}
	return 1
}

// ValidateOrderType validates if order type is valid and returns typed value
func ValidateOrderType(orderType string) (OrderType, error) {
	ot := OrderType(strings.ToLower(orderType))
	if !ot.IsValid() {
		return "", fmt.Errorf("invalid order type: %s. Valid types are: %v", orderType, ValidOrderTypes())
	}
	return ot, nil
}
