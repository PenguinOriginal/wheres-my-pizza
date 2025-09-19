# Руководство по ручному тестированию системы wheres-my-pizza

## Предварительная подготовка

### 1. Запуск зависимостей
Убедитесь, что запущены PostgreSQL и RabbitMQ:

```bash
# PostgreSQL (Docker)
docker run --name postgres-restaurant -e POSTGRES_DB=restaurant_db -e POSTGRES_USER=restaurant_user -e POSTGRES_PASSWORD=restaurant_pass -p 5432:5432 -d postgres:15

# RabbitMQ (Docker)
docker run --name rabbitmq-restaurant -p 5672:5672 -p 15672:15672 -d rabbitmq:3-management
```

### 2. Сборка проекта
```bash
go build -o restaurant-system .
```

### 3. Проверка форматирования (опционально)
```bash
gofumpt -w .
```

## Тестирование сервисов

### Тест 1: Order Service (Прием заказов)

#### Запуск сервиса
```bash
./restaurant-system --mode=order-service --port=3000
```

#### Создание заказа
```bash
curl -X POST http://localhost:3000/orders \
  -H "Content-Type: application/json" \
  -d '{
    "customer_name": "Иван Петров",
    "customer_phone": "+7-911-123-4567",
    "delivery_address": "ул. Ленина, д. 10, кв. 5",
    "items": [
      {
        "name": "Пицца Маргарита",
        "quantity": 2,
        "price": 650.50
      },
      {
        "name": "Кока-кола 0.5л",
        "quantity": 1,
        "price": 120.00
      }
    ]
  }'
```

**Ожидаемый результат:** JSON с номером заказа формата `ORD_YYYYMMDD_NNN`

#### Проверка статуса заказа
```bash
# Замените ORDER_NUMBER на реальный номер заказа
curl http://localhost:3000/orders/ORD_20250919_001/status
```

**Ожидаемый результат:** JSON со статусом заказа:
```json
{
  "order_number": "ORD_20250919_001",
  "status": "pending",
  "updated_at": "2025-09-20T..."
}
```

#### Тест невалидных данных
```bash
# Заказ без обязательных полей
curl -X POST http://localhost:3000/orders \
  -H "Content-Type: application/json" \
  -d '{
    "customer_name": "",
    "items": []
  }'
```

**Ожидаемый результат:** Ошибка валидации (HTTP 400)

### Тест 2: Kitchen Worker (Обработка заказов)

#### Запуск рабочего
```bash
./restaurant-system --mode=kitchen-worker --worker-name="worker-1" --order-types="pizza,drinks" --prefetch=3
```

**Ожидаемые действия:**
1. Воркер должен зарегистрироваться в базе данных
2. Начать обрабатывать заказы из очереди
3. Отправлять heartbeat каждые 30 секунд
4. Обновлять статусы заказов

#### Проверка обработки заказов
Создайте несколько заказов через Order Service и наблюдайте логи Kitchen Worker.

**Ожидаемая последовательность статусов:**
- `pending` → `accepted` → `preparing` → `ready` → `completed`

### Тест 3: Tracking Service (Отслеживание заказов)

#### Запуск сервиса
```bash
./restaurant-system --mode=tracking-service --tracking-port=3002
```

#### Отслеживание заказа
```bash
# Замените ORDER_NUMBER на реальный номер заказа
curl http://localhost:3002/orders/ORD_20250920_001
```

**Ожидаемый результат:** JSON с информацией о заказе и его текущем статусе

#### Получение истории статусов
```bash
curl http://localhost:3002/orders/ORD_20250920_001/status-history
```

**Ожидаемый результат:** Массив всех изменений статуса заказа с временными метками

### Тест 4: Notification Subscriber (Уведомления)

#### Запуск подписчика
```bash
./restaurant-system --mode=notification-subscriber
```

**Ожидаемые действия:**
1. Подключение к RabbitMQ exchange для статусных обновлений
2. Получение и обработка уведомлений о смене статусов заказов

## Интеграционное тестирование

### Полный цикл заказа

1. **Запустите все сервисы в отдельных терминалах:**
   ```bash
   # Терминал 1: Order Service
   ./restaurant-system --mode=order-service --port=3000

   # Терминал 2: Kitchen Worker
   ./restaurant-system --mode=kitchen-worker --worker-name="worker-main" --order-types="pizza,drinks,dessert"

   # Терминал 3: Tracking Service
   ./restaurant-system --mode=tracking-service --tracking-port=3002

   # Терминал 4: Notification Subscriber
   ./restaurant-system --mode=notification-subscriber
   ```

2. **Создайте заказ:**
   ```bash
   curl -X POST http://localhost:3000/orders \
     -H "Content-Type: application/json" \
     -d '{
       "customer_name": "Тестовый клиент",
       "customer_phone": "+7-123-456-7890",
       "delivery_address": "Тестовый адрес",
       "items": [
         {
           "name": "Тестовая пицца",
           "quantity": 1,
           "price": 500.00
         }
       ]
     }'
   ```

3. **Отследите обработку заказа:**
   ```bash
   # Используйте номер заказа из ответа
   curl http://localhost:3002/orders/ORDER_NUMBER
   ```

4. **Проверьте историю статусов:**
   ```bash
   curl http://localhost:3002/orders/ORDER_NUMBER/status-history
   ```

### Тестирование множественных воркеров

Запустите несколько Kitchen Worker с разными специализациями:

```bash
# Воркер для пиццы
./restaurant-system --mode=kitchen-worker --worker-name="pizza-worker" --order-types="pizza"

# Воркер для напитков
./restaurant-system --mode=kitchen-worker --worker-name="drinks-worker" --order-types="drinks"

# Универсальный воркер
./restaurant-system --mode=kitchen-worker --worker-name="universal-worker" --order-types="pizza,drinks,dessert"
```

Создайте заказы с разными типами товаров и убедитесь, что они обрабатываются соответствующими воркерами.

## Тестирование ошибок и восстановления

### Тест отказоустойчивости
1. Остановите Kitchen Worker во время обработки заказа
2. Перезапустите воркер
3. Убедитесь, что заказ продолжает обрабатываться

### Тест переподключения к RabbitMQ
1. Остановите RabbitMQ
2. Запустите сервис (должен пытаться переподключиться)
3. Запустите RabbitMQ обратно
4. Убедитесь, что сервис восстановил соединение

## Проверка логов

Все сервисы должны выводить структурированные JSON логи со следующими полями:
- `timestamp`
- `level`
- `service`
- `action`
- `message`
- `hostname`
- `request_id`

Проверьте, что логи содержат всю необходимую информацию для отладки.

## Проверка базы данных

Подключитесь к PostgreSQL и проверьте таблицы:

```sql
-- Проверка заказов
SELECT * FROM orders;

-- Проверка элементов заказов
SELECT * FROM order_items;

-- Проверка истории статусов
SELECT * FROM order_status_log ORDER BY created_at;

-- Проверка зарегистрированных воркеров
SELECT * FROM workers;
```

## Критерии успешного тестирования

✅ Все сервисы запускаются без ошибок
✅ Заказы создаются и получают корректные номера
✅ Kitchen Worker обрабатывает заказы и обновляет статусы
✅ Tracking Service возвращает актуальную информацию
✅ Notification Subscriber получает уведомления
✅ Логи структурированы и информативны
✅ База данных содержит корректные данные
✅ Система восстанавливается после сбоев

## Известные проблемы для проверки

- Проверьте обработку некорректных JSON в запросах
- Убедитесь в корректном закрытии соединений при завершении
- Проверьте лимиты на количество одновременных подключений
- Тестируйте поведение при переполнении очередей сообщений