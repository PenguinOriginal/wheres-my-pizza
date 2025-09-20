package logger

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"time"

	"wheres-my-pizza/internal/order/model"
)

type LogLevel string

const (
	INFO    LogLevel = "INFO"
	DEBUG   LogLevel = "DEBUG"
	WARNING LogLevel = "WARNING"
	ERROR   LogLevel = "ERROR"
)

type ErrorInfo struct {
	Msg   string `json:"msg"`
	Stack string `json:"stack"`
}

type LogEntry struct {
	Timestamp string                 `json:"timestamp"`
	Level     LogLevel               `json:"level"`
	Service   string                 `json:"service"`
	Action    string                 `json:"action"`
	Message   string                 `json:"message"`
	Hostname  string                 `json:"hostname"`
	RequestID string                 `json:"request_id"`
	Details   map[string]interface{} `json:"details,omitempty"`
	Error     *ErrorInfo             `json:"error,omitempty"`
}

func getHostname() string {
	host, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return host
}

func Log(level LogLevel, service, action, message, requestID string, details map[string]interface{}, errObj error) {
	entry := LogEntry{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Level:     level,
		Service:   service,
		Action:    action,
		Message:   message,
		Hostname:  getHostname(),
		RequestID: requestID,
		Details:   details,
	}

	if level == ERROR && errObj != nil {
		errInfo := &ErrorInfo{Msg: errObj.Error()}

		// Если ошибка не является валидационной, добавляем стек вызовов
		var vErr *model.ValidationError
		if !errors.As(errObj, &vErr) {
			errInfo.Stack = string(debug.Stack())
		}

		// Если есть вложенная ошибка, добавляем её сообщение
		entry.Error = errInfo
	}

	// Сериализуем лог в JSON и выводим в stdout
	data, err := json.Marshal(entry)
	if err != nil {
		fmt.Printf("Failed to marshal log entry: %v\n", err)
		return
	}
	fmt.Println(string(data))
}
