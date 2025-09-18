package models

import (
	"fmt"
	"regexp"
	"strings"
)

// ValidationError represents a validation error
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
	Code    string `json:"code"`
}

// ValidationErrors represents multiple validation errors
type ValidationErrors []ValidationError

// Error implements the error interface for ValidationError
func (ve ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", ve.Field, ve.Message)
}

// Error implements the error interface for ValidationErrors
func (ves ValidationErrors) Error() string {
	if len(ves) == 0 {
		return ""
	}
	if len(ves) == 1 {
		return ves[0].Error()
	}

	var messages []string
	for _, ve := range ves {
		messages = append(messages, ve.Error())
	}
	return strings.Join(messages, "; ")
}

// Add adds a validation error to the collection
func (ves *ValidationErrors) Add(field, message, code string) {
	*ves = append(*ves, ValidationError{
		Field:   field,
		Message: message,
		Code:    code,
	})
}

// HasErrors returns true if there are validation errors
func (ves ValidationErrors) HasErrors() bool {
	return len(ves) > 0
}

// APIError represents an API error response
type APIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}

// Error implements the error interface for APIError
func (ae APIError) Error() string {
	if ae.Details != "" {
		return fmt.Sprintf("%s: %s", ae.Message, ae.Details)
	}
	return ae.Message
}

// OrderValidationRules contains validation rules for orders
type OrderValidationRules struct {
	CustomerNameMinLength    int
	CustomerNameMaxLength    int
	ItemNameMinLength        int
	ItemNameMaxLength        int
	ItemMinQuantity          int
	ItemMaxQuantity          int
	ItemMinPrice             float64
	ItemMaxPrice             float64
	MinItems                 int
	MaxItems                 int
	TableNumberMin           int
	TableNumberMax           int
	DeliveryAddressMinLength int
}

// DefaultOrderValidationRules returns the default validation rules
func DefaultOrderValidationRules() OrderValidationRules {
	return OrderValidationRules{
		CustomerNameMinLength:    1,
		CustomerNameMaxLength:    100,
		ItemNameMinLength:        1,
		ItemNameMaxLength:        50,
		ItemMinQuantity:          1,
		ItemMaxQuantity:          10,
		ItemMinPrice:             0.01,
		ItemMaxPrice:             999.99,
		MinItems:                 1,
		MaxItems:                 20,
		TableNumberMin:           1,
		TableNumberMax:           100,
		DeliveryAddressMinLength: 10,
	}
}

// customerNameRegex allows letters, spaces, hyphens, and apostrophes
var customerNameRegex = regexp.MustCompile(`^[a-zA-Z\s\-']+$`)

// ValidateCreateOrderRequest validates a create order request
func ValidateCreateOrderRequest(req *CreateOrderRequest) ValidationErrors {
	var errors ValidationErrors
	rules := DefaultOrderValidationRules()

	// Validate customer name
	if len(req.CustomerName) < rules.CustomerNameMinLength {
		errors.Add("customer_name", fmt.Sprintf("must be at least %d characters", rules.CustomerNameMinLength), "MIN_LENGTH")
	}
	if len(req.CustomerName) > rules.CustomerNameMaxLength {
		errors.Add("customer_name", fmt.Sprintf("must be at most %d characters", rules.CustomerNameMaxLength), "MAX_LENGTH")
	}
	if !customerNameRegex.MatchString(req.CustomerName) {
		errors.Add("customer_name", "must contain only letters, spaces, hyphens, and apostrophes", "INVALID_FORMAT")
	}

	// Validate order type
	orderType, err := ValidateOrderType(req.OrderType)
	if err != nil {
		errors.Add("order_type", err.Error(), "INVALID_VALUE")
	} else {
		// Validate conditional fields based on order type
		switch orderType {
		case OrderTypeDineIn:
			if req.TableNumber == nil {
				errors.Add("table_number", "is required for dine_in orders", "REQUIRED")
			} else if *req.TableNumber < rules.TableNumberMin || *req.TableNumber > rules.TableNumberMax {
				errors.Add("table_number", fmt.Sprintf("must be between %d and %d", rules.TableNumberMin, rules.TableNumberMax), "OUT_OF_RANGE")
			}
			if req.DeliveryAddress != nil {
				errors.Add("delivery_address", "must not be present for dine_in orders", "NOT_ALLOWED")
			}

		case OrderTypeDelivery:
			if req.DeliveryAddress == nil {
				errors.Add("delivery_address", "is required for delivery orders", "REQUIRED")
			} else if len(*req.DeliveryAddress) < rules.DeliveryAddressMinLength {
				errors.Add("delivery_address", fmt.Sprintf("must be at least %d characters", rules.DeliveryAddressMinLength), "MIN_LENGTH")
			}
			if req.TableNumber != nil {
				errors.Add("table_number", "must not be present for delivery orders", "NOT_ALLOWED")
			}

		case OrderTypeTakeout:
			if req.TableNumber != nil {
				errors.Add("table_number", "must not be present for takeout orders", "NOT_ALLOWED")
			}
			if req.DeliveryAddress != nil {
				errors.Add("delivery_address", "must not be present for takeout orders", "NOT_ALLOWED")
			}
		}
	}

	// Validate items
	if len(req.Items) < rules.MinItems {
		errors.Add("items", fmt.Sprintf("must contain at least %d item", rules.MinItems), "MIN_ITEMS")
	}
	if len(req.Items) > rules.MaxItems {
		errors.Add("items", fmt.Sprintf("must contain at most %d items", rules.MaxItems), "MAX_ITEMS")
	}

	for i, item := range req.Items {
		fieldPrefix := fmt.Sprintf("items[%d]", i)

		// Validate item name
		if len(item.Name) < rules.ItemNameMinLength {
			errors.Add(fieldPrefix+".name", fmt.Sprintf("must be at least %d characters", rules.ItemNameMinLength), "MIN_LENGTH")
		}
		if len(item.Name) > rules.ItemNameMaxLength {
			errors.Add(fieldPrefix+".name", fmt.Sprintf("must be at most %d characters", rules.ItemNameMaxLength), "MAX_LENGTH")
		}

		// Validate quantity
		if item.Quantity < rules.ItemMinQuantity {
			errors.Add(fieldPrefix+".quantity", fmt.Sprintf("must be at least %d", rules.ItemMinQuantity), "MIN_VALUE")
		}
		if item.Quantity > rules.ItemMaxQuantity {
			errors.Add(fieldPrefix+".quantity", fmt.Sprintf("must be at most %d", rules.ItemMaxQuantity), "MAX_VALUE")
		}

		// Validate price
		if item.Price < rules.ItemMinPrice {
			errors.Add(fieldPrefix+".price", fmt.Sprintf("must be at least %.2f", rules.ItemMinPrice), "MIN_VALUE")
		}
		if item.Price > rules.ItemMaxPrice {
			errors.Add(fieldPrefix+".price", fmt.Sprintf("must be at most %.2f", rules.ItemMaxPrice), "MAX_VALUE")
		}
	}

	return errors
}

// ValidateWorkerName validates a worker name
func ValidateWorkerName(name string) error {
	if len(name) == 0 {
		return fmt.Errorf("worker name is required")
	}
	if len(name) > 50 {
		return fmt.Errorf("worker name must be at most 50 characters")
	}

	// Worker name should only contain alphanumeric characters, underscores, and hyphens
	workerNameRegex := regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	if !workerNameRegex.MatchString(name) {
		return fmt.Errorf("worker name must contain only alphanumeric characters, underscores, and hyphens")
	}

	return nil
}

// ValidationErrorResponse represents the API response for validation errors
type ValidationErrorResponse struct {
	Message string           `json:"message"`
	Errors  ValidationErrors `json:"errors"`
}

// NewValidationErrorResponse creates a new validation error response
func NewValidationErrorResponse(errors ValidationErrors) ValidationErrorResponse {
	return ValidationErrorResponse{
		Message: "Validation failed",
		Errors:  errors,
	}
}

// BadRequestError creates a 400 Bad Request error
func BadRequestError(message string) APIError {
	return APIError{
		Code:    400,
		Message: message,
	}
}

// NotFoundError creates a 404 Not Found error
func NotFoundError(resource string) APIError {
	return APIError{
		Code:    404,
		Message: fmt.Sprintf("%s not found", resource),
	}
}

// InternalServerError creates a 500 Internal Server Error
func InternalServerError(details string) APIError {
	return APIError{
		Code:    500,
		Message: "Internal server error",
		Details: details,
	}
}

// ConflictError creates a 409 Conflict error
func ConflictError(message string) APIError {
	return APIError{
		Code:    409,
		Message: message,
	}
}
