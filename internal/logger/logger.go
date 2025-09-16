// Реализует структурированное JSON логирование в stdout
// Предоставляет функции логирования с обязательными полями (timestamp, level, service и т.д.)
// Обрабатывает форматирование объектов ошибок со стек-трейсами - хз что это значит
package logger

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"time"
)

type LogEntry struct {
	Timestamp string                 `json:"timestamp"`
	Level     string                 `json:"level"`
	Service   string                 `json:"service"`
	Action    string                 `json:"action"`
	Message   string                 `json:"message"`
	Hostname  string                 `json:"hostname"`
	RequestID string                 `json:"request_id"`
	Error     *ErrorDetails          `json:"error,omitempty"`
	Details   map[string]interface{} `json:"details,omitempty"`
}

type ErrorDetails struct {
	Msg   string `json:"msg"`
	Stack string `json:"stack"`
}

type Logger struct {
	serviceName string
	hostname    string
}

func NewLogger(serviceName string) *Logger {
	hostname, _ := os.Hostname()
	return &Logger{
		serviceName: serviceName,
		hostname:    hostname,
	}
}

func (l *Logger) Info(requestID, action, message string) {
	l.log("INFO", requestID, action, message, nil, nil)
}

func (l *Logger) Debug(requestID, action, message string) {
	l.log("DEBUG", requestID, action, message, nil, nil)
}

func (l *Logger) Error(requestID, action, message string, err error) {
	var errorDetails *ErrorDetails
	if err != nil {
		errorDetails = &ErrorDetails{
			Msg:   err.Error(),
			Stack: getStackTrace(),
		}
	}
	l.log("ERROR", requestID, action, message, errorDetails, nil)
}

func (l *Logger) log(level, requestID, action, message string, errorDetails *ErrorDetails, details map[string]interface{}) {
	entry := LogEntry{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Level:     level,
		Service:   l.serviceName,
		Action:    action,
		Message:   message,
		Hostname:  l.hostname,
		RequestID: requestID,
		Error:     errorDetails,
		Details:   details,
	}

	jsonBytes, err := json.Marshal(entry)
	if err != nil {
		// Fallback логирование
		fmt.Fprintf(os.Stderr, "Logger error: %v\n", err)
		fmt.Fprintf(os.Stdout, "level=%s service=%s action=%s message=%s\n",
			level, l.serviceName, action, message)
		return
	}
	fmt.Fprintln(os.Stdout, string(jsonBytes))
}

// Stack trace - это список функций, которые вызывались до момента ошибки, показывающий путь выполнения кода
// Нужна для дебаггинга, показывает, где именно произошла ошибка
// На INFO и DEBUG не нужна
func getStackTrace() string {
	buf := make([]byte, 1024)
	n := runtime.Stack(buf, false)
	return string(buf[:n])
}

// --- Использование ---

// В каждом сервисе
// func NewOrderService() *OrderService {
//     logger := logger.NewLogger("order-service")
//     return &OrderService{logger: logger}
// }

// func (os *OrderService) CreateOrder(requestID string, order *Order) error {
//     os.logger.Debug(requestID, "order_received", "Processing new order")

//     if err := validateOrder(order); err != nil {
//         os.logger.Error(requestID, "validation_failed", "Order validation failed", err)
//         return err
//     }

//     os.logger.Info(requestID, "order_created", "Order created successfully")
//     return nil
// }
