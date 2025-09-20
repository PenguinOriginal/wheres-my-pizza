# Wheres My Pizza - Distributed Restaurant Order Management System

A distributed restaurant order management system built in Go using microservices architecture, RabbitMQ message queues, and PostgreSQL database. This system simulates a real-world restaurant workflow from order placement to completion.

## 🏗️ Architecture Overview

This project implements a **hybrid microservices architecture** with the following characteristics:

### **Shared Database Architecture**
- **Single PostgreSQL Database**: All services share one database instance
- **Shared Models**: Common data structures across all services
- **Monorepo Structure**: Single repository containing all services
- **Rationale**: Simplified development and deployment while maintaining service separation through well-defined boundaries

### **Services Architecture**

```
┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐
│   Order Service │    │ Kitchen Worker  │    │Tracking Service │    │ Notification    │
│   (HTTP API)    │    │  (Background)   │    │   (HTTP API)    │    │  Subscriber     │
│   Port: 3000    │    │                 │    │   Port: 3002    │    │  (Background)   │
└─────────────────┘    └─────────────────┘    └─────────────────┘    └─────────────────┘
         │                       │                       │                       │
         └───────────────────────┼───────────────────────┼───────────────────────┘
                                 │                       │
                    ┌─────────────────────────────────────────────────────┐
                    │              Shared PostgreSQL Database             │
                    │  ┌─────────┐ ┌─────────────┐ ┌─────────────────┐   │
                    │  │ orders  │ │order_items  │ │order_status_log │   │
                    │  └─────────┘ └─────────────┘ └─────────────────┘   │
                    │  ┌─────────┐                                       │
                    │  │workers  │                                       │
                    │  └─────────┘                                       │
                    └─────────────────────────────────────────────────────┘
                                             │
                    ┌─────────────────────────────────────────────────────┐
                    │                RabbitMQ Message Broker             │
                    │  ┌─────────────────┐  ┌─────────────────────────┐  │
                    │  │  orders_topic   │  │ notifications_fanout    │  │
                    │  │   (routing)     │  │     (broadcast)         │  │
                    │  └─────────────────┘  └─────────────────────────┘  │
                    └─────────────────────────────────────────────────────┘
```

## 📋 Table of Contents

- [Quick Start](#quick-start)
- [Service Modes](#service-modes)
- [Database Schema](#database-schema)
- [Message Queue Patterns](#message-queue-patterns)
- [Configuration](#configuration)
- [Testing](#testing)
- [Architecture Decisions](#architecture-decisions)
- [Development Guidelines](#development-guidelines)

## 🚀 Quick Start

### Prerequisites
- Go 1.23.1+
- Docker & Docker Compose
- PostgreSQL and RabbitMQ (via Docker)

### 1. Start Infrastructure
```bash
docker-compose up -d
```

### 2. Build Application
```bash
go build -o restaurant-system .
```

### 3. Run Services

**Order Service** (Order Management API):
```bash
./restaurant-system --mode=order-service --port=3000
```

**Kitchen Worker** (Order Processing):
```bash
./restaurant-system --mode=kitchen-worker --worker-name=chef_mario
```

**Tracking Service** (Order Status API):
```bash
./restaurant-system --mode=tracking-service --tracking-port=3002
```

**Notification Subscriber** (Status Updates):
```bash
./restaurant-system --mode=notification-subscriber
```

### 4. Test the System

**Create an order**:
```bash
curl -X POST http://localhost:3000/orders \
  -H "Content-Type: application/json" \
  -d '{
    "customer_name": "John Doe",
    "order_type": "takeout",
    "items": [
      {"name": "Margherita Pizza", "quantity": 1, "price": 15.99}
    ]
  }'
```

**Track order status**:
```bash
curl http://localhost:3002/orders/ORD_20250920_001/status
```

## 🎛️ Service Modes

### Order Service (`--mode=order-service`)
- **Purpose**: HTTP API for receiving customer orders
- **Port**: 3000 (configurable with `--port`)
- **Responsibilities**:
  - Order validation and creation
  - Priority calculation based on order value
  - Order number generation (`ORD_YYYYMMDD_NNN`)
  - Message publishing to RabbitMQ

### Kitchen Worker (`--mode=kitchen-worker`)
- **Purpose**: Background service for order processing
- **Responsibilities**:
  - Worker registration with duplicate prevention
  - Order consumption from message queues
  - Status updates (received → cooking → ready)
  - Heartbeat mechanism for health monitoring
  - Graceful shutdown handling

**Worker Specialization**:
```bash
# General worker (handles all order types)
./restaurant-system --mode=kitchen-worker --worker-name=chef_anna

# Specialized worker (delivery orders only)
./restaurant-system --mode=kitchen-worker --worker-name=chef_luigi --order-types=delivery
```

### Tracking Service (`--mode=tracking-service`)
- **Purpose**: Read-only HTTP API for order tracking
- **Port**: 3002 (configurable with `--tracking-port`)
- **Endpoints**:
  - `GET /orders/{order_number}/status` - Current order status
  - `GET /orders/{order_number}/history` - Order lifecycle history
  - `GET /workers/status` - Kitchen worker status with offline detection

### Notification Subscriber (`--mode=notification-subscriber`)
- **Purpose**: Demonstrates fanout messaging pattern
- **Responsibilities**:
  - Consumes status update messages
  - Displays human-readable notifications
  - Fanout pattern demonstration

## 🗄️ Database Schema

### Core Tables

**`orders`** - Main order records:
```sql
CREATE TABLE orders (
    id SERIAL PRIMARY KEY,
    number TEXT UNIQUE NOT NULL,           -- ORD_YYYYMMDD_NNN format
    customer_name TEXT NOT NULL,
    type TEXT NOT NULL,                    -- dine_in, takeout, delivery
    table_number INTEGER,                  -- Required for dine_in
    delivery_address TEXT,                 -- Required for delivery
    total_amount DECIMAL(10,2) NOT NULL,
    priority INTEGER DEFAULT 1,           -- 1, 5, or 10 based on amount
    status TEXT DEFAULT 'received',       -- received, cooking, ready, completed, cancelled
    processed_by TEXT,                    -- Worker name
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);
```

**`order_items`** - Individual order items:
```sql
CREATE TABLE order_items (
    id SERIAL PRIMARY KEY,
    order_id INTEGER REFERENCES orders(id),
    name TEXT NOT NULL,
    quantity INTEGER NOT NULL,
    price DECIMAL(8,2) NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);
```

**`order_status_log`** - Audit trail:
```sql
CREATE TABLE order_status_log (
    id SERIAL PRIMARY KEY,
    order_id INTEGER REFERENCES orders(id),
    status TEXT,
    changed_by TEXT,
    changed_at TIMESTAMPTZ DEFAULT NOW(),
    notes TEXT
);
```

**`workers`** - Kitchen worker registry:
```sql
CREATE TABLE workers (
    id SERIAL PRIMARY KEY,
    name TEXT UNIQUE NOT NULL,
    type TEXT NOT NULL,                   -- general, specialized
    status TEXT DEFAULT 'online',        -- online, offline
    last_seen TIMESTAMPTZ DEFAULT NOW(),
    orders_processed INTEGER DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT NOW()
);
```

## 📨 Message Queue Patterns

### 1. Work Queue Pattern (Order Distribution)
- **Exchange**: `orders_topic` (topic exchange)
- **Routing Keys**: `kitchen.{order_type}.{priority}`
- **Purpose**: Distribute orders to available workers
- **Behavior**: Each order processed by exactly one worker

### 2. Publish/Subscribe Pattern (Status Updates)
- **Exchange**: `notifications_fanout` (fanout exchange)
- **Purpose**: Broadcast status changes to all subscribers
- **Behavior**: All subscribers receive copies of status updates

### 3. Message Properties
- **Persistence**: All messages are persistent (`delivery_mode: 2`)
- **Priority**: Messages have priority based on order value
- **Acknowledgment**: Manual acknowledgment with error handling

## ⚙️ Configuration

### config.yaml
```yaml
# Database Configuration
database:
  host: localhost
  port: 5432
  user: restaurant_user
  password: restaurant_pass
  database: restaurant_db

# RabbitMQ Configuration
rabbitmq:
  host: localhost
  port: 5672
  user: guest
  password: guest
```

### Environment Variables
- `CONFIG_PATH`: Override config file path

## 🧪 Testing

### Run Tests
```bash
go test ./...
```

### Format Code
```bash
gofumpt -w .
```

### Manual Testing
See `MANUAL_TESTING.md` for comprehensive test scenarios.

## 🏛️ Architecture Decisions

### Why Shared Database?

**Advantages**:
- **Simplified Development**: Single database to manage and migrate
- **ACID Transactions**: Cross-service data consistency
- **Reduced Complexity**: No distributed transaction coordination
- **Performance**: No network calls between services for data access

**Trade-offs**:
- **Tight Coupling**: Services share database schema
- **Scaling Limitations**: Single database bottleneck
- **Deployment Dependencies**: Schema changes affect all services

### Why Monorepo?

**Benefits**:
- **Shared Code**: Common models and utilities
- **Atomic Changes**: Cross-service changes in single commit
- **Simplified CI/CD**: Single build and deployment pipeline
- **Consistency**: Unified coding standards and patterns

### Message Queue Strategy

**Topic Exchange for Orders**:
- Enables routing by order type and priority
- Supports worker specialization
- Allows complex routing rules

**Fanout Exchange for Notifications**:
- Broadcasts to all interested parties
- Supports multiple notification channels
- Decouples producers from consumers

## 🛠️ Development Guidelines

### Code Standards
- **Formatting**: Must use `gofumpt` formatting
- **Packages**: Only built-in Go packages, `pgx/v5`, and `github.com/rabbitmq/amqp091-go`
- **Logging**: Structured JSON logging with required fields

### Required Log Fields
```json
{
  "timestamp": "2024-12-16T10:30:00.000Z",
  "level": "INFO",
  "service": "order-service",
  "action": "order_created",
  "message": "Order created successfully",
  "hostname": "server-01",
  "request_id": "req-123456"
}
```

### Order Number Format
- **Pattern**: `ORD_YYYYMMDD_NNN`
- **Reset**: Daily sequence reset at UTC midnight
- **Atomic**: Thread-safe generation using database sequences

### Priority Calculation
- **Priority 10**: Orders > $100
- **Priority 5**: Orders $50-$100
- **Priority 1**: All other orders

### Worker Behavior
- **Heartbeat**: 30-second intervals
- **Offline Detection**: 60+ seconds without heartbeat
- **Graceful Shutdown**: Proper status updates and message acknowledgment

## 🚨 Important Implementation Notes

### Transaction Boundaries
- **Order Creation**: Single transaction for order, items, and status log
- **Status Updates**: Transactional updates with message publishing
- **Worker Registration**: Atomic duplicate checking

### Error Handling
- **Database Failures**: Proper transaction rollback
- **RabbitMQ Failures**: Graceful degradation with error logging
- **Validation Errors**: Detailed error messages

### Scalability Considerations
- **Horizontal Scaling**: Multiple workers supported
- **Load Distribution**: Priority-based message routing
- **Health Monitoring**: Worker heartbeat system

### Migration Strategy
- **No Down Migrations**: Simplified schema management
- **Fixed Schema**: Stable table structures
- **Automatic Migration**: Applied on service startup

## 📝 Notes

This project demonstrates distributed system concepts while maintaining practical simplicity through shared database architecture. The hybrid approach balances microservices benefits with development efficiency, making it suitable for medium-scale applications where eventual consistency complexities are unnecessary.

The shared database pattern, while not pure microservices, reflects real-world architectural decisions where team velocity and system simplicity often outweigh theoretical purity.