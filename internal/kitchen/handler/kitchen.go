package handler

import (
	"context"
	"fmt"
	"time"

	"wheres-my-pizza/internal/kitchen/messaging"
	"wheres-my-pizza/internal/kitchen/model"
	"wheres-my-pizza/pkg/logger"

	orderModel "wheres-my-pizza/internal/order/model"
)

// WorkerStorage определяет интерфейс для работы с данными работников кухни
type WorkerStorage interface {
	CreateOrUpdateWorker(ctx context.Context, name string, workerType string, orderTypes []string) (*model.Worker, error)
	UpdateWorkerHeartbeat(ctx context.Context, id int) error
	SetWorkerOffline(ctx context.Context, id int) error
	IncrementProcessedOrders(ctx context.Context, id int) error
}

// OrderStorage определяет интерфейс для работы с данными заказов
type OrderStorage interface {
	UpdateOrderStatus(ctx context.Context, orderNumber string, status string, processedBy string) error
	CreateStatusLog(ctx context.Context, orderNumber string, status string, changedBy string, notes *string) error
	GetOrderByNumber(ctx context.Context, orderNumber string) (*orderModel.Order, error)
}

// StatusNotifier определяет интерфейс для отправки уведомлений о статусах
type StatusNotifier interface {
	SendStatusUpdate(ctx context.Context, update *messaging.StatusUpdateMessage) error
}

// KitchenHandler обрабатывает заказы на кухне ресторана
type KitchenHandler struct {
	workerStorage  WorkerStorage
	orderStorage   OrderStorage
	statusNotifier StatusNotifier
}

// NewKitchenHandler создает новый обработчик кухонных заказов
func NewKitchenHandler(workerStorage WorkerStorage, orderStorage OrderStorage, statusNotifier StatusNotifier) *KitchenHandler {
	return &KitchenHandler{
		workerStorage:  workerStorage,
		orderStorage:   orderStorage,
		statusNotifier: statusNotifier,
	}
}

// RegisterKitchenWorker регистрирует нового работника кухни в системе
func (h *KitchenHandler) RegisterKitchenWorker(ctx context.Context, name string, orderTypes []string) (*model.Worker, error) {
	// Определяем тип работника на основе специализации
	workerType := "general"
	if len(orderTypes) > 0 {
		workerType = "specialized"
	}

	// Создаем или обновляем запись работника в БД
	worker, err := h.workerStorage.CreateOrUpdateWorker(ctx, name, workerType, orderTypes)
	if err != nil {
		return nil, fmt.Errorf("failed to register kitchen worker: %w", err)
	}

	return worker, nil
}

// SendWorkerHeartbeat отправляет сигнал активности работника
func (h *KitchenHandler) SendWorkerHeartbeat(ctx context.Context, workerID int) error {
	return h.workerStorage.UpdateWorkerHeartbeat(ctx, workerID)
}

// SetWorkerOffline помечает работника как неактивного
func (h *KitchenHandler) SetWorkerOffline(ctx context.Context, workerID int) error {
	return h.workerStorage.SetWorkerOffline(ctx, workerID)
}

// ProcessKitchenOrder обрабатывает заказ на кухне от получения до готовности
func (h *KitchenHandler) ProcessKitchenOrder(ctx context.Context, worker *model.Worker, orderMsg *messaging.OrderMessage) error {
	// Получаем request ID из контекста для трейсинга
	rid := ""
	if v := ctx.Value("request_id"); v != nil {
		if str, ok := v.(string); ok {
			rid = str
		}
	}

	logger.Log(logger.DEBUG, "kitchen-worker", "order_processing_started", "начата обработка заказа на кухне", rid,
		map[string]interface{}{
			"order_number": orderMsg.OrderNumber,
			"worker_name":  worker.Name,
			"order_type":   orderMsg.OrderType,
		}, nil)

	// Проверяем, может ли специализированный работник обработать данный тип заказа
	if len(worker.OrderTypes) > 0 {
		canHandle := false
		for _, supportedType := range worker.OrderTypes {
			if supportedType == orderMsg.OrderType {
				canHandle = true
				break
			}
		}
		if !canHandle {
			logger.Log(logger.DEBUG, "kitchen-worker", "order_rejected", "работник не может обработать данный тип заказа", rid,
				map[string]interface{}{
					"order_number":      orderMsg.OrderNumber,
					"order_type":        orderMsg.OrderType,
					"supported_types":   worker.OrderTypes,
				}, nil)
			return fmt.Errorf("worker %s cannot handle order type %s", worker.Name, orderMsg.OrderType)
		}
	}

	// Переводим заказ в статус "готовится"
	if err := h.orderStorage.UpdateOrderStatus(ctx, orderMsg.OrderNumber, "cooking", worker.Name); err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "status_update_failed", "не удалось обновить статус на 'готовится'", rid,
			map[string]interface{}{
				"order_number": orderMsg.OrderNumber,
				"error":        err.Error(),
			}, err)
		return fmt.Errorf("failed to update order status to cooking: %w", err)
	}

	// Записываем изменение статуса в журнал
	if err := h.orderStorage.CreateStatusLog(ctx, orderMsg.OrderNumber, "cooking", worker.Name, nil); err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "status_log_failed", "не удалось создать запись в журнале статусов", rid,
			map[string]interface{}{
				"order_number": orderMsg.OrderNumber,
				"error":        err.Error(),
			}, err)
		return fmt.Errorf("failed to create cooking status log: %w", err)
	}

	// Отправляем уведомление о начале приготовления
	cookingNotification := &messaging.StatusUpdateMessage{
		OrderNumber:         orderMsg.OrderNumber,
		OldStatus:           "received",
		NewStatus:           "cooking",
		ChangedBy:           worker.Name,
		Timestamp:           time.Now(),
		EstimatedCompletion: time.Now().Add(10 * time.Minute),
	}
	if err := h.statusNotifier.SendStatusUpdate(ctx, cookingNotification); err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "notification_failed", "не удалось отправить уведомление о приготовлении", rid,
			map[string]interface{}{
				"order_number": orderMsg.OrderNumber,
				"error":        err.Error(),
			}, err)
	}

	// Определяем время приготовления в зависимости от типа заказа
	var cookingDuration time.Duration
	switch orderMsg.OrderType {
	case "dine_in":
		cookingDuration = 8 * time.Second  // В зале - быстрое обслуживание
	case "takeout":
		cookingDuration = 10 * time.Second // На вынос - стандартное время
	case "delivery":
		cookingDuration = 12 * time.Second // Доставка - с запасом времени
	default:
		cookingDuration = 10 * time.Second // По умолчанию
	}

	// Имитируем процесс приготовления
	logger.Log(logger.DEBUG, "kitchen-worker", "order_cooking", "заказ готовится", rid,
		map[string]interface{}{
			"order_number":    orderMsg.OrderNumber,
			"cooking_duration": cookingDuration.String(),
		}, nil)
	time.Sleep(cookingDuration)

	// Переводим заказ в статус "готов"
	if err := h.orderStorage.UpdateOrderStatus(ctx, orderMsg.OrderNumber, "ready", worker.Name); err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "status_update_failed", "не удалось обновить статус на 'готов'", rid,
			map[string]interface{}{
				"order_number": orderMsg.OrderNumber,
				"error":        err.Error(),
			}, err)
		return fmt.Errorf("failed to update order status to ready: %w", err)
	}

	// Записываем готовность в журнал
	if err := h.orderStorage.CreateStatusLog(ctx, orderMsg.OrderNumber, "ready", worker.Name, nil); err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "status_log_failed", "не удалось создать запись о готовности", rid,
			map[string]interface{}{
				"order_number": orderMsg.OrderNumber,
				"error":        err.Error(),
			}, err)
		return fmt.Errorf("failed to create ready status log: %w", err)
	}

	// Увеличиваем счетчик обработанных заказов у работника
	if err := h.workerStorage.IncrementProcessedOrders(ctx, worker.ID); err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "worker_stats_update_failed", "не удалось обновить статистику работника", rid,
			map[string]interface{}{
				"worker_id":    worker.ID,
				"order_number": orderMsg.OrderNumber,
				"error":        err.Error(),
			}, err)
	}

	// Отправляем уведомление о готовности заказа
	readyNotification := &messaging.StatusUpdateMessage{
		OrderNumber:         orderMsg.OrderNumber,
		OldStatus:           "cooking",
		NewStatus:           "ready",
		ChangedBy:           worker.Name,
		Timestamp:           time.Now(),
		EstimatedCompletion: time.Now(), // Заказ уже готов
	}
	if err := h.statusNotifier.SendStatusUpdate(ctx, readyNotification); err != nil {
		logger.Log(logger.ERROR, "kitchen-worker", "notification_failed", "не удалось отправить уведомление о готовности", rid,
			map[string]interface{}{
				"order_number": orderMsg.OrderNumber,
				"error":        err.Error(),
			}, err)
	}

	logger.Log(logger.INFO, "kitchen-worker", "order_completed", "заказ успешно обработан на кухне", rid,
		map[string]interface{}{
			"order_number":     orderMsg.OrderNumber,
			"worker_name":      worker.Name,
			"cooking_duration": cookingDuration.String(),
			"total_processed":  worker.OrdersProcessed + 1,
		}, nil)

	return nil
}