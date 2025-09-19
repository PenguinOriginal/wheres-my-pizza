package messaging

import (
	"time"
)

// OrderMessage представляет сообщение о заказе, поступающем на кухню
type OrderMessage struct {
	OrderNumber     string  `json:"order_number"`     // Номер заказа в формате ORD_YYYYMMDD_NNN
	CustomerName    string  `json:"customer_name"`    // Имя клиента
	OrderType       string  `json:"order_type"`       // Тип заказа: dine_in, takeout, delivery
	TableNumber     *int    `json:"table_number,omitempty"`     // Номер столика (для dine_in)
	DeliveryAddress *string `json:"delivery_address,omitempty"` // Адрес доставки (для delivery)
	OrderItems      []struct {
		Name     string  `json:"name"`     // Название блюда
		Quantity int     `json:"quantity"` // Количество порций
		Price    float64 `json:"price"`    // Цена за единицу
	} `json:"items"`             // Список позиций заказа
	TotalAmount float64 `json:"total_amount"` // Общая сумма заказа
	Priority    int     `json:"priority"`     // Приоритет заказа (1-3, где 3 - высший)
	DeliveryTag uint64  `json:"-"`            // Тег для подтверждения сообщения RabbitMQ
}

// StatusUpdateMessage представляет уведомление об изменении статуса заказа
type StatusUpdateMessage struct {
	OrderNumber         string    `json:"order_number"`         // Номер заказа
	OldStatus           string    `json:"old_status"`           // Предыдущий статус
	NewStatus           string    `json:"new_status"`           // Новый статус
	ChangedBy           string    `json:"changed_by"`           // Кто изменил статус (имя работника)
	Timestamp           time.Time `json:"timestamp"`            // Время изменения статуса
	EstimatedCompletion time.Time `json:"estimated_completion"` // Примерное время готовности
	DeliveryTag         uint64    `json:"-"`                    // Тег для подтверждения RabbitMQ
}