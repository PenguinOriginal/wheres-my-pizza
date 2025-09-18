package models

import (
	"fmt"
	"time"
)

// OrderNumberGenerator handles order number generation
type OrderNumberGenerator struct {
	DateFormat string
	Prefix     string
}

// NewOrderNumberGenerator creates a new order number generator
func NewOrderNumberGenerator() *OrderNumberGenerator {
	return &OrderNumberGenerator{
		DateFormat: "20060102", // YYYYMMDD
		Prefix:     "ORD",
	}
}

// GenerateOrderNumber generates a unique order number in format ORD_YYYYMMDD_NNN
func (ong *OrderNumberGenerator) GenerateOrderNumber(date time.Time, sequence int) string {
	return fmt.Sprintf("%s_%s_%03d", ong.Prefix, date.Format(ong.DateFormat), sequence)
}

// ParseOrderNumber parses an order number and returns its components
func (ong *OrderNumberGenerator) ParseOrderNumber(orderNumber string) (date time.Time, sequence int, err error) {
	var dateStr string
	n, parseErr := fmt.Sscanf(orderNumber, ong.Prefix+"_%8s_%03d", &dateStr, &sequence)
	if parseErr != nil || n != 2 {
		return time.Time{}, 0, fmt.Errorf("invalid order number format: %s", orderNumber)
	}

	date, err = time.Parse(ong.DateFormat, dateStr)
	if err != nil {
		return time.Time{}, 0, fmt.Errorf("invalid date in order number: %s", orderNumber)
	}

	return date, sequence, nil
}

// CookingTime represents cooking times for different order types
type CookingTime struct {
	DineIn   time.Duration
	Takeout  time.Duration
	Delivery time.Duration
}

// DefaultCookingTimes returns the default cooking times as specified in requirements
func DefaultCookingTimes() CookingTime {
	return CookingTime{
		DineIn:   8 * time.Second,
		Takeout:  10 * time.Second,
		Delivery: 12 * time.Second,
	}
}

// GetCookingTime returns cooking time for the given order type
func (ct CookingTime) GetCookingTime(orderType OrderType) time.Duration {
	switch orderType {
	case OrderTypeDineIn:
		return ct.DineIn
	case OrderTypeTakeout:
		return ct.Takeout
	case OrderTypeDelivery:
		return ct.Delivery
	default:
		return ct.Takeout // default fallback
	}
}

// CalculateEstimatedCompletion calculates estimated completion time
func (ct CookingTime) CalculateEstimatedCompletion(orderType OrderType, startTime time.Time) time.Time {
	cookingTime := ct.GetCookingTime(orderType)
	return startTime.Add(cookingTime)
}

// ServiceMode represents the different service modes
type ServiceMode string

const (
	ServiceModeOrderService           ServiceMode = "order-service"
	ServiceModeKitchenWorker          ServiceMode = "kitchen-worker"
	ServiceModeTrackingService        ServiceMode = "tracking-service"
	ServiceModeNotificationSubscriber ServiceMode = "notification-subscriber"
)

// ValidServiceModes returns all valid service modes
func ValidServiceModes() []ServiceMode {
	return []ServiceMode{
		ServiceModeOrderService,
		ServiceModeKitchenWorker,
		ServiceModeTrackingService,
		ServiceModeNotificationSubscriber,
	}
}

// IsValid checks if the service mode is valid
func (sm ServiceMode) IsValid() bool {
	for _, valid := range ValidServiceModes() {
		if sm == valid {
			return true
		}
	}
	return false
}

// String returns the string representation of ServiceMode
func (sm ServiceMode) String() string {
	return string(sm)
}

// Pagination represents pagination parameters
type Pagination struct {
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
	Offset   int `json:"-"`
}

// NewPagination creates a new pagination with default values
func NewPagination(page, pageSize int) *Pagination {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	return &Pagination{
		Page:     page,
		PageSize: pageSize,
		Offset:   (page - 1) * pageSize,
	}
}

// PaginatedResponse represents a paginated API response
type PaginatedResponse struct {
	Data       interface{} `json:"data"`
	Page       int         `json:"page"`
	PageSize   int         `json:"page_size"`
	Total      int         `json:"total"`
	TotalPages int         `json:"total_pages"`
}

// NewPaginatedResponse creates a new paginated response
func NewPaginatedResponse(data interface{}, pagination *Pagination, total int) *PaginatedResponse {
	totalPages := (total + pagination.PageSize - 1) / pagination.PageSize
	return &PaginatedResponse{
		Data:       data,
		Page:       pagination.Page,
		PageSize:   pagination.PageSize,
		Total:      total,
		TotalPages: totalPages,
	}
}

// HealthCheck represents a health check response
type HealthCheck struct {
	Status    string                `json:"status"`
	Timestamp time.Time             `json:"timestamp"`
	Service   string                `json:"service"`
	Version   string                `json:"version,omitempty"`
	Checks    map[string]HealthItem `json:"checks,omitempty"`
}

// HealthItem represents an individual health check item
type HealthItem struct {
	Status  string        `json:"status"`
	Message string        `json:"message,omitempty"`
	Latency time.Duration `json:"latency,omitempty"`
}

// HealthStatus represents health check statuses
type HealthStatus string

const (
	HealthStatusHealthy   HealthStatus = "healthy"
	HealthStatusUnhealthy HealthStatus = "unhealthy"
	HealthStatusDegraded  HealthStatus = "degraded"
)

// NewHealthCheck creates a new health check response
func NewHealthCheck(service string) *HealthCheck {
	return &HealthCheck{
		Status:    string(HealthStatusHealthy),
		Timestamp: time.Now(),
		Service:   service,
		Checks:    make(map[string]HealthItem),
	}
}

// AddCheck adds a health check item
func (hc *HealthCheck) AddCheck(name string, status HealthStatus, message string, latency time.Duration) {
	hc.Checks[name] = HealthItem{
		Status:  string(status),
		Message: message,
		Latency: latency,
	}

	// Update overall status based on individual checks
	if status == HealthStatusUnhealthy {
		hc.Status = string(HealthStatusUnhealthy)
	} else if status == HealthStatusDegraded && hc.Status == string(HealthStatusHealthy) {
		hc.Status = string(HealthStatusDegraded)
	}
}

// LogEntry represents a structured log entry
type LogEntry struct {
	Timestamp time.Time              `json:"timestamp"`
	Level     string                 `json:"level"`
	Service   string                 `json:"service"`
	Action    string                 `json:"action"`
	Message   string                 `json:"message"`
	Hostname  string                 `json:"hostname"`
	RequestID string                 `json:"request_id"`
	Error     *LogError              `json:"error,omitempty"`
	Details   map[string]interface{} `json:"details,omitempty"`
}

// LogError represents error information in logs
type LogError struct {
	Message string `json:"msg"`
	Stack   string `json:"stack"`
}

// LogLevel represents log levels
type LogLevel string

const (
	LogLevelInfo  LogLevel = "INFO"
	LogLevelDebug LogLevel = "DEBUG"
	LogLevelError LogLevel = "ERROR"
)

// NewLogEntry creates a new log entry
func NewLogEntry(level LogLevel, service, action, message, hostname, requestID string) *LogEntry {
	return &LogEntry{
		Timestamp: time.Now(),
		Level:     string(level),
		Service:   service,
		Action:    action,
		Message:   message,
		Hostname:  hostname,
		RequestID: requestID,
	}
}

// WithError adds error information to the log entry
func (le *LogEntry) WithError(err error, stack string) *LogEntry {
	le.Error = &LogError{
		Message: err.Error(),
		Stack:   stack,
	}
	return le
}

// WithDetails adds additional details to the log entry
func (le *LogEntry) WithDetails(details map[string]interface{}) *LogEntry {
	le.Details = details
	return le
}
