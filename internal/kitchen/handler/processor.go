package handler

import (
	"context"
	"fmt"

	"wheres-my-pizza/internal/kitchen/messaging"
	"wheres-my-pizza/internal/kitchen/model"
	"wheres-my-pizza/pkg/logger"
)

// StartOrderProcessing запускает обработку заказов для работника кухни
func (h *KitchenHandler) StartOrderProcessing(ctx context.Context, orderConsumer *messaging.OrderConsumer, worker *model.Worker, concurrentWorkers int) error {
	// Получаем канал с заказами от потребителя сообщений
	orderMessages, err := orderConsumer.ConsumeKitchenOrders(ctx)
	if err != nil {
		return fmt.Errorf("failed to start consuming kitchen orders: %w", err)
	}

	// Запускаем несколько горутин для параллельной обработки заказов
	for workerIndex := 0; workerIndex < concurrentWorkers; workerIndex++ {
		go h.processOrdersWorker(ctx, workerIndex, orderMessages, orderConsumer, worker)
	}

	return nil
}

// processOrdersWorker обрабатывает заказы в отдельной горутине
func (h *KitchenHandler) processOrdersWorker(ctx context.Context, workerIndex int, orderMessages <-chan *messaging.OrderMessage, orderConsumer *messaging.OrderConsumer, worker *model.Worker) {
	// Получаем request ID из контекста
	rid := ""
	if v := ctx.Value("request_id"); v != nil {
		if str, ok := v.(string); ok {
			rid = str
		}
	}

	logger.Log(logger.DEBUG, "kitchen-worker", "processing_worker_started", "запущен обработчик заказов", rid,
		map[string]interface{}{
			"worker_index": workerIndex,
			"worker_name":  worker.Name,
		}, nil)

	for {
		select {
		case <-ctx.Done():
			logger.Log(logger.DEBUG, "kitchen-worker", "processing_worker_stopped", "остановлен обработчик заказов", rid,
				map[string]interface{}{
					"worker_index": workerIndex,
					"worker_name":  worker.Name,
				}, nil)
			return

		case orderMessage, ok := <-orderMessages:
			if !ok {
				logger.Log(logger.INFO, "kitchen-worker", "order_channel_closed", "канал заказов закрыт", rid,
					map[string]interface{}{
						"worker_index": workerIndex,
						"worker_name":  worker.Name,
					}, nil)
				return
			}

			// Обрабатываем заказ на кухне
			if err := h.ProcessKitchenOrder(ctx, worker, orderMessage); err != nil {
				logger.Log(logger.ERROR, "kitchen-worker", "order_processing_failed", "не удалось обработать заказ", rid,
					map[string]interface{}{
						"order_number": orderMessage.OrderNumber,
						"worker_name":  worker.Name,
						"worker_index": workerIndex,
						"error":        err.Error(),
					}, err)

				// Отклоняем сообщение с возможностью повторной обработки
				if nackErr := orderConsumer.NackOrderMessage(orderMessage.DeliveryTag, true); nackErr != nil {
					logger.Log(logger.ERROR, "kitchen-worker", "message_nack_failed", "не удалось отклонить сообщение", rid,
						map[string]interface{}{
							"order_number": orderMessage.OrderNumber,
							"delivery_tag": orderMessage.DeliveryTag,
							"error":        nackErr.Error(),
						}, nackErr)
				}
				continue
			}

			// Подтверждаем успешную обработку заказа
			if ackErr := orderConsumer.AckOrderMessage(orderMessage.DeliveryTag); ackErr != nil {
				logger.Log(logger.ERROR, "kitchen-worker", "message_ack_failed", "не удалось подтвердить обработку сообщения", rid,
					map[string]interface{}{
						"order_number": orderMessage.OrderNumber,
						"delivery_tag": orderMessage.DeliveryTag,
						"error":        ackErr.Error(),
					}, ackErr)
			} else {
				logger.Log(logger.DEBUG, "kitchen-worker", "order_acknowledged", "заказ успешно подтвержден", rid,
					map[string]interface{}{
						"order_number": orderMessage.OrderNumber,
						"worker_name":  worker.Name,
						"worker_index": workerIndex,
					}, nil)
			}
		}
	}
}