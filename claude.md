# Claude Configuration for wheres-my-pizza Restaurant System

## Project Overview
This is a distributed restaurant order management system built in Go using microservices architecture, RabbitMQ message queues, and PostgreSQL database. The system simulates a real-world restaurant workflow from order placement to completion tracking.

## Architecture Components
- **Order Service**: HTTP API (port 3000) for receiving customer orders via POST /orders
- **Kitchen Worker**: Background service for processing orders with worker specialization
- **Tracking Service**: Read-only HTTP API (port 3002) for order status and worker monitoring
- **Notification Service**: Fanout subscriber for real-time order status updates

## Development Guidelines

### Code Standards
- Only built-in Go packages, `pgx/v5`, and `github.com/rabbitmq/amqp091-go` allowed
- Structured JSON logging to stdout with required fields: `timestamp`, `level`, `service`, `action`, `message`, `hostname`, `request_id`
- Configuration via `config.yaml` file with database and RabbitMQ settings
- All database operations must be transactional where appropriate
- Implement proper error handling without panics

### Build Requirements
The project must compile with:
```bash
go build -o restaurant-system .
```

### Service Modes
The application supports multiple modes via `--mode` flag:
- `order-service`: HTTP API for order creation with validation and priority assignment
- `kitchen-worker`: Background worker with specialization (--order-types) and heartbeat mechanism
- `tracking-service`: Read-only API for order status, history, and worker monitoring
- `notification-subscriber`: Status update subscriber with fanout pattern

### Database Schema
PostgreSQL tables with complete schema:

**orders**: Main order records
- Fields: id, created_at, updated_at, number (ORD_YYYYMMDD_NNN), customer_name, type, table_number, delivery_address, total_amount, priority, status, processed_by, completed_at
- Status values: received, cooking, ready, completed, cancelled

**order_items**: Individual items per order
- Fields: id, created_at, order_id, name, quantity, price

**order_status_log**: Audit trail for status changes
- Fields: id, created_at, order_id, status, changed_by, changed_at, notes

**workers**: Kitchen worker registry
- Fields: id, created_at, name, type, status, last_seen, orders_processed

### Message Queue Architecture
**Exchange Types:**
- `orders_topic`: Topic exchange for order routing (kitchen.{type}.{priority})
- `notifications_fanout`: Fanout exchange for status broadcasts

**Queue Patterns:**
- Work Queue: Orders distributed by routing key to specialized workers
- Publish/Subscribe: Status updates broadcast to all notification subscribers
- Message properties: persistent delivery_mode=2, priority-based routing

### API Endpoints

**Order Service (port 3000):**
- POST /orders - Create new order with validation

**Tracking Service (port 3002):**
- GET /orders/{order_number}/status - Current order status
- GET /orders/{order_number}/history - Order status history
- GET /workers/status - All worker statuses

### Validation Rules
**Order validation:**
- customer_name: 1-100 chars, no special chars except spaces/hyphens/apostrophes
- order_type: 'dine_in', 'takeout', 'delivery'
- items: 1-20 items max
- item.quantity: 1-10, item.price: 0.01-999.99
- Conditional: dine_in requires table_number (1-100), delivery requires delivery_address (min 10 chars)

**Priority assignment:**
- Priority 10: >$100 total
- Priority 5: $50-$100 total
- Priority 1: <$50 total

### Worker Behavior
- Registration with duplicate name detection
- Specialization via --order-types flag (comma-separated)
- Heartbeat mechanism (--heartbeat-interval, default 30s)
- Graceful shutdown handling (SIGINT/SIGTERM)
- Message acknowledgment patterns (ack/nack/requeue)
- Cooking simulation: dine_in=8s, takeout=10s, delivery=12s

### Testing Commands
- Run tests: `go test ./...`
- Build: `go build -o restaurant-system .`

### Docker Services Required
- PostgreSQL database
- RabbitMQ message broker

## Configuration Format (config.yaml)
```yaml
database:
  host: localhost
  port: 5432
  user: restaurant_user
  password: restaurant_pass
  database: restaurant_db

rabbitmq:
  host: localhost
  port: 5672
  user: guest
  password: guest
```

## Key Implementation Requirements
- Transactional database operations with rollback on failure
- RabbitMQ connection handling with reconnection logic
- Graceful shutdown for all services
- Proper message acknowledgement patterns
- Order number generation with daily reset (ORD_YYYYMMDD_NNN)
- Worker specialization and load distribution
- Structured logging with correlation IDs
- Input validation and error handling
- Idempotent message processing

## Critical Assessment Criteria
The project is evaluated on:
- Successful compilation and runtime stability
- Complete API functionality for all endpoints
- Proper database transaction handling
- Correct RabbitMQ message patterns and acknowledgments
- Structured JSON logging implementation
- YAML configuration support
- Error handling without crashes
- Service mode switching via --mode flag