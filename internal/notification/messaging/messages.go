package messaging

import "time"

// StatusUpdateMessage представляет уведомление об изменении статуса заказа
type StatusUpdateMessage struct {
	OrderNumber         string    `json:"order_number"`         // Номер заказа в системе
	OldStatus           string    `json:"old_status"`           // Предыдущий статус заказа
	NewStatus           string    `json:"new_status"`           // Новый статус заказа
	ChangedBy           string    `json:"changed_by"`           // Кто изменил статус (работник)
	Timestamp           time.Time `json:"timestamp"`            // Время изменения статуса
	EstimatedCompletion time.Time `json:"estimated_completion"` // Ожидаемое время завершения
	DeliveryTag         uint64    `json:"-"`                    // Тег RabbitMQ для подтверждения
}