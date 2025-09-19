package service

import (
	"context"

	"restaurant-system/internal/kitchen/infrastructure/rmq"
	"restaurant-system/internal/kitchen/model"
)

func (s *KitchenService) StartConsuming(ctx context.Context, consumer *rmq.OrderConsumer, worker *model.Worker, workerCount int) error {
	msgs, err := consumer.ConsumeOrders(ctx)
	if err != nil {
		return err
	}

	for i := 0; i < workerCount; i++ {
		go func(id int) {
			for {
				select {
				case <-ctx.Done():
					return
				case msg, ok := <-msgs:
					if !ok {
						return
					}

					if err := s.ProcessOrder(ctx, worker, msg); err != nil {
						_ = consumer.NackMessage(msg.DeliveryTag, true)
						continue
					}

					_ = consumer.AckMessage(msg.DeliveryTag)
				}
			}
		}(i)
	}

	return nil
}
