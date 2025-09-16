// Worker struct and related methods
// Константы статусов работников и методы валидации
package models

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"time"
)

// WorkerStatus represents the status of a kitchen worker
type WorkerStatus string

const (
	WorkerStatusOnline  WorkerStatus = "online"
	WorkerStatusOffline WorkerStatus = "offline"
)

// WorkerType represents the type/specialization of a worker
type WorkerType string

const (
	WorkerTypeGeneral  WorkerType = "general"
	WorkerTypeDineIn   WorkerType = "dine_in"
	WorkerTypeTakeout  WorkerType = "takeout"
	WorkerTypeDelivery WorkerType = "delivery"
)

// Worker represents a kitchen worker
type Worker struct {
	ID              int          `json:"id" db:"id"`
	CreatedAt       time.Time    `json:"created_at" db:"created_at"`
	Name            string       `json:"name" db:"name"`
	Type            WorkerType   `json:"type" db:"type"`
	Status          WorkerStatus `json:"status" db:"status"`
	LastSeen        time.Time    `json:"last_seen" db:"last_seen"`
	OrdersProcessed int          `json:"orders_processed" db:"orders_processed"`
}

// WorkerStatusResponse represents the API response for worker status
type WorkerStatusResponse struct {
	WorkerName      string    `json:"worker_name"`
	Status          string    `json:"status"`
	OrdersProcessed int       `json:"orders_processed"`
	LastSeen        time.Time `json:"last_seen"`
}

// WorkersStatusResponse represents the API response for all workers status
type WorkersStatusResponse []WorkerStatusResponse

// WorkerRegistration represents the data needed to register a worker
type WorkerRegistration struct {
	Name              string      `json:"name"`
	Type              WorkerType  `json:"type"`
	OrderTypes        []OrderType `json:"order_types,omitempty"`
	HeartbeatInterval int         `json:"heartbeat_interval"`
	PrefetchCount     int         `json:"prefetch_count"`
}

// ValidWorkerStatuses returns all valid worker statuses
func ValidWorkerStatuses() []WorkerStatus {
	return []WorkerStatus{WorkerStatusOnline, WorkerStatusOffline}
}

// ValidWorkerTypes returns all valid worker types
func ValidWorkerTypes() []WorkerType {
	return []WorkerType{WorkerTypeGeneral, WorkerTypeDineIn, WorkerTypeTakeout, WorkerTypeDelivery}
}

// IsValid checks if the worker status is valid
func (ws WorkerStatus) IsValid() bool {
	for _, valid := range ValidWorkerStatuses() {
		if ws == valid {
			return true
		}
	}
	return false
}

// IsValid checks if the worker type is valid
func (wt WorkerType) IsValid() bool {
	for _, valid := range ValidWorkerTypes() {
		if wt == valid {
			return true
		}
	}
	return false
}

// String returns the string representation of WorkerStatus
func (ws WorkerStatus) String() string {
	return string(ws)
}

// String returns the string representation of WorkerType
func (wt WorkerType) String() string {
	return string(wt)
}

// Value implements the driver.Valuer interface for WorkerStatus
func (ws WorkerStatus) Value() (driver.Value, error) {
	return string(ws), nil
}

// Scan implements the sql.Scanner interface for WorkerStatus
func (ws *WorkerStatus) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	switch s := value.(type) {
	case string:
		*ws = WorkerStatus(s)
	case []byte:
		*ws = WorkerStatus(s)
	default:
		return fmt.Errorf("cannot scan %T into WorkerStatus", value)
	}
	return nil
}

// Value implements the driver.Valuer interface for WorkerType
func (wt WorkerType) Value() (driver.Value, error) {
	return string(wt), nil
}

// Scan implements the sql.Scanner interface for WorkerType
func (wt *WorkerType) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	switch s := value.(type) {
	case string:
		*wt = WorkerType(s)
	case []byte:
		*wt = WorkerType(s)
	default:
		return fmt.Errorf("cannot scan %T into WorkerType", value)
	}
	return nil
}

// CanProcessOrderType checks if worker can process the given order type
func (w *Worker) CanProcessOrderType(orderType OrderType) bool {
	// General workers can process all order types
	if w.Type == WorkerTypeGeneral {
		return true
	}

	// Specialized workers can only process their specific type
	switch w.Type {
	case WorkerTypeDineIn:
		return orderType == OrderTypeDineIn
	case WorkerTypeTakeout:
		return orderType == OrderTypeTakeout
	case WorkerTypeDelivery:
		return orderType == OrderTypeDelivery
	default:
		return false
	}
}

// IsOnline checks if worker is considered online based on heartbeat threshold
func (w *Worker) IsOnline(heartbeatThreshold time.Duration) bool {
	if w.Status == WorkerStatusOffline {
		return false
	}
	return time.Since(w.LastSeen) <= heartbeatThreshold
}

// ParseOrderTypes parses comma-separated order types string
func ParseOrderTypes(orderTypesStr string) ([]OrderType, error) {
	if orderTypesStr == "" {
		return []OrderType{}, nil
	}

	types := strings.Split(orderTypesStr, ",")
	result := make([]OrderType, 0, len(types))

	for _, typeStr := range types {
		typeStr = strings.TrimSpace(typeStr)
		if typeStr == "" {
			continue
		}

		orderType, err := ValidateOrderType(typeStr)
		if err != nil {
			return nil, err
		}

		result = append(result, orderType)
	}

	return result, nil
}

// DetermineWorkerType determines worker type based on order types specialization
func DetermineWorkerType(orderTypes []OrderType) WorkerType {
	if len(orderTypes) == 0 {
		return WorkerTypeGeneral
	}

	if len(orderTypes) == 1 {
		switch orderTypes[0] {
		case OrderTypeDineIn:
			return WorkerTypeDineIn
		case OrderTypeTakeout:
			return WorkerTypeTakeout
		case OrderTypeDelivery:
			return WorkerTypeDelivery
		}
	}

	// If multiple order types, consider it general
	return WorkerTypeGeneral
}
