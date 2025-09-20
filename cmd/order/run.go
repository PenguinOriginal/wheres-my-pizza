package order

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"wheres-my-pizza/internal/order/handler"
	"wheres-my-pizza/internal/order/infrastructure/pg"
	"wheres-my-pizza/internal/order/infrastructure/rmq"
	"wheres-my-pizza/internal/order/service"
	"wheres-my-pizza/pkg/logger"
	"wheres-my-pizza/pkg/rabbitmq"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(ctx context.Context, dbPool *pgxpool.Pool, rmqClient *rabbitmq.RabbitMQ, port int, maxConcurrent int, requestID string) {
	// Инициализация репозиториев и сервисов
	orderRepo := pg.NewOrderRepository(dbPool)
	orderPublisher, err := rmq.NewOrderPublisher(rmqClient)
	if err != nil {
		logger.Log(logger.ERROR, "order-service", "order_publisher_init_failed", "failed to initialize order publisher", requestID, nil, err)
		return
	}

	// Инициализация сервисов и обработчиков
	orderService := service.NewOrderService(orderRepo, orderPublisher)
	orderHandler := handler.NewOrderHandler(orderService)

	// Настройка HTTP сервера и маршрутов
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), "request_id", fmt.Sprintf("req-%d", time.Now().UnixNano()))
		orderHandler.CreateOrderHandler(w, r.WithContext(ctx))
	})
	mux.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), "request_id", fmt.Sprintf("req-%d", time.Now().UnixNano()))
		orderHandler.GetOrdersHandler(w, r.WithContext(ctx))
	})
	mux.HandleFunc("GET /orders/{orderNumber}/status", func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), "request_id", fmt.Sprintf("req-%d", time.Now().UnixNano()))
		orderHandler.GetOrderStatusHandler(w, r.WithContext(ctx))
	})
	mux.HandleFunc("GET /orders/{orderNumber}", func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), "request_id", fmt.Sprintf("req-%d", time.Now().UnixNano()))
		orderHandler.GetOrderHandler(w, r.WithContext(ctx))
	})

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: mux,
	}

	logger.Log(logger.INFO, "order-service", "service_started", "Order Service started", requestID,
		map[string]interface{}{"port": port, "max_concurrent": maxConcurrent}, nil)

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Log(logger.ERROR, "order-service", "http_server_failed", "HTTP server failed", requestID,
				map[string]interface{}{"error": err.Error()}, err)
		}
	}()

	// Ожидание сигнала завершения
	<-ctx.Done()

	// Завершение работы сервиса
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Log(logger.ERROR, "order-service", "shutdown_failed", "failed to shutdown server", requestID,
			map[string]interface{}{"error": err.Error()}, err)
	}

	logger.Log(logger.INFO, "order-service", "service_stopped", "Order Service stopped", requestID, nil, nil)
}
