# Claude Configuration for wheres-my-pizza Restaurant System

## Project Overview
This is a distributed restaurant order management system built in Go using microservices architecture, RabbitMQ message queues, and PostgreSQL database.

## Architecture Components
- **Order Service**: HTTP API for receiving customer orders
- **Kitchen Worker**: Background service for processing orders  
- **Tracking Service**: Read-only API for order status tracking
- **Notification Service**: Subscriber for order status updates

## Development Guidelines

### Code Standards
- Must use `gofumpt` formatting
- Only built-in Go packages, `pgx/v5`, and `github.com/rabbitmq/amqp091-go` allowed
- Structured JSON logging to stdout with required fields: `timestamp`, `level`, `service`, `action`, `message`, `hostname`, `request_id`
- Configuration via `config.yaml` file

### Build Requirements
The project must compile with:
```bash
go build -o restaurant-system .
```

### Service Modes
The application supports multiple modes via `--mode` flag:
- `order-service`: HTTP API on port 3000 for order creation
- `kitchen-worker`: Background worker for order processing  
- `tracking-service`: HTTP API on port 3002 for order tracking
- `notification-subscriber`: Status update subscriber

### Database Schema
PostgreSQL tables:
- `orders`: Main order records with status tracking
- `order_items`: Individual items per order
- `order_status_log`: Audit trail for status changes
- `workers`: Kitchen worker registry

### Message Queue Patterns
- **Work Queue**: Orders distributed to available workers
- **Publish/Subscribe**: Status updates broadcast to subscribers
- **Routing**: Messages routed by order type and priority

### Testing Commands
- Run tests: `go test ./...`
- Format code: `gofumpt -w .`
- Build: `go build -o restaurant-system .`

### Docker Services Required
- PostgreSQL database
- RabbitMQ message broker

## Key Implementation Notes
- All database operations must be transactional
- RabbitMQ connections must handle reconnection
- Implement graceful shutdown for all services
- Message acknowledgement patterns (ack/nack/requeue)
- Order number generation: `ORD_YYYYMMDD_NNN` format
- Priority-based message routing
- Worker specialization by order type