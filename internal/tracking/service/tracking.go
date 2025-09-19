package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"restaurant-system/internal/tracking/model"
	"restaurant-system/pkg/logger"

	workerModel "restaurant-system/internal/kitchen/model"
	orderModel "restaurant-system/internal/order/model"
)

type OrderRepository interface {
	GetOrderSummary(ctx context.Context, orderNumber string) (*model.OrderSummary, error)
	GetOrderHistory(ctx context.Context, orderNumber string) ([]*orderModel.OrderStatusLog, error)
}

type WorkerRepository interface {
	GetWorkersStatus(ctx context.Context) ([]*workerModel.Worker, error)
}

type TrackingService struct {
	orderRepo  OrderRepository
	workerRepo WorkerRepository
}

func NewTrackingService(orderRepo OrderRepository, workerRepo WorkerRepository) *TrackingService {
	return &TrackingService{orderRepo: orderRepo, workerRepo: workerRepo}
}

func (s *TrackingService) GetOrderStatus(ctx context.Context, orderNumber string) (map[string]interface{}, error) {
	summary, err := s.orderRepo.GetOrderSummary(ctx, orderNumber)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("order not found")
		}
		return nil, fmt.Errorf("failed to get order summary: %w", err)
	}

	result := map[string]interface{}{
		"order_number":   summary.Number,
		"current_status": summary.Status,
		"updated_at":     summary.UpdatedAt.Format(time.RFC3339),
	}

	if summary.ProcessedBy != nil {
		result["processed_by"] = *summary.ProcessedBy
	}
	if summary.EstimatedCompletion != nil {
		result["estimated_completion"] = summary.EstimatedCompletion.Format(time.RFC3339)
	}

	return result, nil
}

func (s *TrackingService) GetOrderHistory(ctx context.Context, orderNumber string) ([]map[string]interface{}, error) {
	history, err := s.orderRepo.GetOrderHistory(ctx, orderNumber)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("order not found")
		}
		return nil, fmt.Errorf("failed to get order history: %w", err)
	}

	var result []map[string]interface{}
	for _, log := range history {
		result = append(result, map[string]interface{}{
			"status":     log.Status,
			"timestamp":  log.ChangedAt.Format(time.RFC3339),
			"changed_by": log.ChangedBy,
		})
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("order not found")
	}

	return result, nil
}

func (s *TrackingService) GetWorkersStatus(ctx context.Context) ([]map[string]interface{}, error) {
	workers, err := s.workerRepo.GetWorkersStatus(ctx)
	if err != nil {
		logger.Log(logger.ERROR, "tracking-service", "db_query_failed", "failed to query workers status", "", nil, err)
		return []map[string]interface{}{}, fmt.Errorf("failed to get workers status")
	}

	result := make([]map[string]interface{}, 0, len(workers))
	for _, w := range workers {
		result = append(result, map[string]interface{}{
			"worker_name":      w.Name,
			"status":           w.Status,
			"orders_processed": w.OrdersProcessed,
			"last_seen":        w.LastSeen.Format(time.RFC3339),
		})
	}

	return result, nil
}
