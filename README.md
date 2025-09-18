# Where's My Pizza - Restaurant Order Management System

Распределенная система управления заказами ресторана на Go с микросервисной архитектурой.

## 🚀 Быстрый старт

### Предварительные требования
- Docker и Docker Compose
- Go 1.21+
- PostgreSQL client (опционально для тестирования)

### 1. Запуск инфраструктуры
```bash
# Запускаем PostgreSQL и RabbitMQ
docker-compose up -d

# Проверяем что сервисы запущены
docker ps
```

### 2. Сборка приложения
```bash
# Компилируем приложение
go build -o restaurant-system .

# Проверяем что миграции работают
./restaurant-system --mode=migrate
```

## 🧪 Тестирование системы

### Шаг 1: Запуск Notification Subscriber
В первом терминале:
```bash
./restaurant-system --mode=notification-subscriber
```
Вы должны увидеть:
```
✅ Connected to Postgres
✅ Connected to RabbitMQ
📢 Starting notification subscriber
Started consuming status update notifications
```

### Шаг 2: Запуск Kitchen Worker
Во втором терминале:
```bash
./restaurant-system --mode=kitchen-worker --worker-name="test-worker" --order-types="dine_in,takeout"
```
Вы должны увидеть:
```
🍳 Starting kitchen worker 'test-worker'
   Specializations: [dine_in takeout]
Worker registered successfully
Started consuming orders
```

### Шаг 3: Создание тестового заказа
В третьем терминале выполните SQL команды:

```bash
# Подключение к базе данных
docker exec -it wheres-my-pizza-postgres-1 psql -U restaurant_user -d restaurant_db

# Создание тестового заказа
INSERT INTO orders (number, customer_name, type, table_number, total_amount, priority, status)
VALUES ('ORD_20250919_001', 'Тест Клиент', 'dine_in', 5, 1250.00, 2, 'received');

# Добавление позиций в заказ
INSERT INTO order_items (order_id, name, quantity, price)
SELECT id, 'Маргарита пицца', 2, 550.00 FROM orders WHERE number = 'ORD_20250919_001';

INSERT INTO order_items (order_id, name, quantity, price)
SELECT id, 'Кока-кола', 1, 150.00 FROM orders WHERE number = 'ORD_20250919_001';
```

### Шаг 4: Отправка заказа в очередь
Создайте файл `test-message.py`:
```python
import pika
import json

# Установите pika: pip install pika

connection = pika.BlockingConnection(pika.ConnectionParameters('localhost'))
channel = connection.channel()

# Объявляем exchange
channel.exchange_declare(exchange='orders_exchange', exchange_type='direct', durable=True)

# Сообщение для заказа
message = {
    "order_number": "ORD_20250919_001",
    "order_type": "dine_in",
    "priority": 2,
    "table_number": 5
}

# Отправляем сообщение
channel.basic_publish(
    exchange='orders_exchange',
    routing_key='order.dine_in.2',
    body=json.dumps(message),
    properties=pika.BasicProperties(delivery_mode=2)
)

print("Заказ отправлен!")
connection.close()
```

Запустите:
```bash
python test-message.py
```

## 📊 Проверка результатов

### 1. Логи Kitchen Worker
Вы должны увидеть в терминале worker'а:
```
Order received: ORD_20250919_001
Processing order: ORD_20250919_001
Order status changed: received -> cooking
Order status changed: cooking -> ready
Order completed: ORD_20250919_001
```

### 2. Логи Notification Subscriber
В терминале subscriber'а должны появиться уведомления:
```
Notification for order ORD_20250919_001: Status changed from 'received' to 'cooking' by test-worker
Notification for order ORD_20250919_001: Status changed from 'cooking' to 'ready' by test-worker
```

### 3. Проверка в базе данных
```sql
-- Проверяем статус заказа
SELECT * FROM orders WHERE number = 'ORD_20250919_001';

-- Проверяем историю изменений
SELECT * FROM order_status_log WHERE order_id = (
    SELECT id FROM orders WHERE number = 'ORD_20250919_001'
) ORDER BY changed_at;

-- Проверяем статистику worker'а
SELECT * FROM workers WHERE name = 'test-worker';
```

### 4. Использование представлений
```sql
-- Полная информация о заказе
SELECT * FROM order_details WHERE number = 'ORD_20250919_001';

-- История заказа
SELECT * FROM order_history WHERE order_number = 'ORD_20250919_001';

-- Статистика worker'ов
SELECT * FROM worker_stats;

-- Статус очереди
SELECT * FROM queue_status;
```

## 🔧 Troubleshooting

### Проблемы с подключением к БД
```bash
# Проверка доступности PostgreSQL
docker exec wheres-my-pizza-postgres-1 pg_isready

# Проверка логов PostgreSQL
docker logs wheres-my-pizza-postgres-1
```

### Проблемы с RabbitMQ
```bash
# Проверка статуса RabbitMQ
docker exec wheres-my-pizza-rabbitmq-1 rabbitmqctl status

# Веб-интерфейс RabbitMQ
# http://localhost:15672 (guest/guest)
```

### Сброс миграций (если нужно)
```sql
-- Подключитесь к БД и выполните:
DELETE FROM schema_migrations WHERE filename = '006_create_views_and_optimizations.sql';

-- Или полный сброс (ОСТОРОЖНО!)
DROP TABLE IF EXISTS schema_migrations CASCADE;
```

## 📈 Расширенное тестирование

### Тест с несколькими worker'ами
```bash
# Терминал 1: Универсальный worker
./restaurant-system --mode=kitchen-worker --worker-name="universal-worker"

# Терминал 2: Специализированный worker
./restaurant-system --mode=kitchen-worker --worker-name="pizza-specialist" --order-types="dine_in"
```

### Тест производительности
```bash
# Создание множественных заказов
for i in {1..10}; do
  docker exec wheres-my-pizza-postgres-1 psql -U restaurant_user -d restaurant_db -c "
    INSERT INTO orders (number, customer_name, type, total_amount, priority, status)
    VALUES ('ORD_20250919_00$i', 'Клиент $i', 'takeout', 500.00, 1, 'received');
  "
done
```

### Мониторинг
```bash
# Статистика обработки
SELECT * FROM get_processing_stats(CURRENT_DATE, CURRENT_DATE);

# Очистка старых заказов (тест функции)
SELECT cleanup_old_orders(0); -- Удалит завершенные заказы
```

## 🏗️ Архитектура

### Особенности архитектуры:
- **Shared Database**: Все сервисы используют одну БД для простоты координации
- **Shared Models**: Общие структуры данных между сервисами
- **Monorepo**: Один репозиторий для всех сервисов
- **Прагматичный подход**: Не используем порты/интерфейсы как в hexagonal architecture, так как технологии (PostgreSQL, RabbitMQ) стабильны

### Компоненты системы:
- **Kitchen Worker**: Обрабатывает заказы из очереди
- **Notification Subscriber**: Получает уведомления об изменениях
- **Database**: PostgreSQL с миграциями и представлениями
- **Message Queue**: RabbitMQ для асинхронной обработки

### Режимы запуска:
- `--mode=kitchen-worker`: Работник кухни
- `--mode=notification-subscriber`: Подписчик уведомлений
- `--mode=migrate`: Только миграции БД

### Параметры Worker'а:
- `--worker-name`: Имя работника (обязательно)
- `--order-types`: Специализация (опционально)
- `--heartbeat-interval`: Интервал heartbeat в секундах
- `--prefetch`: Количество сообщений для предзагрузки