package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"wheres-my-pizza/internal/order/model"
	"wheres-my-pizza/internal/order/service"
	"wheres-my-pizza/pkg/logger"
)

type OrderHandler struct {
	service *service.OrderService
}

func NewOrderHandler(s *service.OrderService) *OrderHandler {
	return &OrderHandler{service: s}
}

func (h *OrderHandler) CreateOrderHandler(w http.ResponseWriter, r *http.Request) {
	// Если в контексте запроса уже есть request_id, используем его, иначе генерируем новый
	rid := fmt.Sprintf("req-%d", time.Now().UnixNano())
	ctx := context.WithValue(r.Context(), "request_id", rid)

	var req model.CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Log(logger.ERROR, "order-service", "request_parse_failed", "failed to parse request body", rid, nil, err)
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	order := &model.Order{
		CustomerName:    req.CustomerName,
		Type:            req.OrderType,
		TableNumber:     req.TableNumber,
		DeliveryAddress: req.DeliveryAddress,
	}

	for _, item := range req.Items {
		order.Items = append(order.Items, model.OrderItem{
			Name:     item.Name,
			Quantity: item.Quantity,
			Price:    item.Price,
		})
	}

	result, err := h.service.CreateOrder(ctx, order)
	if err != nil {
		logger.Log(logger.ERROR, "order-service", "order_creation_failed", "failed to create order", rid,
			map[string]interface{}{"customer_name": req.CustomerName}, err)

		// Если ошибка валидации, возвращаем 400 с деталями ошибки
		if vErr, ok := err.(*model.ValidationError); ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(vErr)
			return
		}

		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	logger.Log(logger.DEBUG, "order-service", "order_received", "new order received", rid,
		map[string]interface{}{"order_number": result.Number, "customer_name": result.CustomerName}, nil)

	// Формируем ответ
	response := map[string]interface{}{
		"order_number": result.Number,
		"status":       result.Status,
		"total_amount": result.TotalAmount,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(response)
	if err != nil {
		return
	}
}

func (h *OrderHandler) GetOrdersHandler(w http.ResponseWriter, r *http.Request) {
	rid := fmt.Sprintf("req-%d", time.Now().UnixNano())
	ctx := context.WithValue(r.Context(), "request_id", rid)

	// Парсим параметры пагинации
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page <= 0 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 10
	}

	orders, total, err := h.service.GetOrders(ctx, page, limit)
	if err != nil {
		logger.Log(logger.ERROR, "order-service", "get_orders_failed", "failed to get orders", rid, nil, err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	response := map[string]interface{}{
		"orders": orders,
		"total":  total,
		"page":   page,
		"limit":  limit,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(response)
	if err != nil {
		return
	}
}

func (h *OrderHandler) GetOrderHandler(w http.ResponseWriter, r *http.Request) {
	rid := fmt.Sprintf("req-%d", time.Now().UnixNano())
	ctx := context.WithValue(r.Context(), "request_id", rid)

	orderNumber := r.URL.Path[len("/orders/"):]
	if orderNumber == "" {
		http.Error(w, "Order number is required", http.StatusBadRequest)
		return
	}

	order, err := h.service.GetOrder(ctx, orderNumber)
	if err != nil {
		logger.Log(logger.ERROR, "order-service", "get_order_failed", "failed to get order", rid,
			map[string]interface{}{"order_number": orderNumber}, err)
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(order)
	if err != nil {
		return
	}
}

func (h *OrderHandler) GetOrderStatusHandler(w http.ResponseWriter, r *http.Request) {
	rid := fmt.Sprintf("req-%d", time.Now().UnixNano())
	ctx := context.WithValue(r.Context(), "request_id", rid)

	orderNumber := r.URL.Path[len("/orders/"):]
	// Remove "/status" suffix to get order number
	if len(orderNumber) > 7 && orderNumber[len(orderNumber)-7:] == "/status" {
		orderNumber = orderNumber[:len(orderNumber)-7]
	}

	if orderNumber == "" {
		http.Error(w, "Order number is required", http.StatusBadRequest)
		return
	}

	order, err := h.service.GetOrder(ctx, orderNumber)
	if err != nil {
		logger.Log(logger.ERROR, "order-service", "get_order_status_failed", "failed to get order status", rid,
			map[string]interface{}{"order_number": orderNumber}, err)
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}

	response := map[string]interface{}{
		"order_number": order.Number,
		"status":       order.Status,
		"updated_at":   order.UpdatedAt,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(response)
	if err != nil {
		return
	}
}
