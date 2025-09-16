Здесь я собрала все инструкции по проекту, которые тебе нужно знать до начала работы.

КАК ЗАПУСКАЕТСЯ СИСТЕМА

# Каждая команда начинает ОДИГ сервис в отдельном терминале
./restaurant-system --mode=order-service --port=3000
./restaurant-system --mode=kitchen-worker --worker-name="chef_mario"
./restaurant-system --mode=tracking-service --port=3002  
./restaurant-system --mode=notification-subscriber

* Не используем docker-compose
* Каждый сервис работает отдельно от другого. Если один из сервисов крашится и перестает работать, другие продолжают
* Каждый сервис нужно выключать отдельно

Пример:

# Terminal 1 - Order Service
./restaurant-system --mode=order-service --port=3000

# Terminal 2 - Kitchen Worker 1
./restaurant-system --mode=kitchen-worker --worker-name="chef_mario"

# Terminal 3 - Kitchen Worker 2 (опционально запускаем другой воркер)
./restaurant-system --mode=kitchen-worker --worker-name="chef_luigi" --order-types="delivery"

# Terminal 4 - Tracking Service
./restaurant-system --mode=tracking-service --port=3002

# Terminal 5 - Notification Subscriber
./restaurant-system --mode=notification-subscriber

-------------------------------------------------------------------------------------------------------------------------------

КАК МЫ РАЗДЕЛИМ ФАЙЛЫ И ПАПКИ

Общие файлы:
internal/config
internal/database
internal/logger
internal/models
internal/rabbitmq

Камила (Person A):
services/order
services/tracking

Мадияр (Person B):
services/kitchen
services/notification

* Не трогать чужие файлы, чтобы избежать конфликта при мердже

-------------------------------------------------------------------------------------------------------------------------------

ПРО ФАЙЛОВУЮ СТРУКТУРУ ПРОЕКТА И АРХИТЕКТУРУ
* Проект использует событийно-ориентированную микросервисную архитектуру с асинхронной коммуникацией через message broker
* Каждый сервис запускается и работает отдельно
* По идее не совсем микросервисы, потому что имеют общую бдшку
* Есть элементы hexagonal architecture:
Модели в /internal/models/

Адаптеры:
HTTP handlers (внешние адаптеры)
Database connections (внутренние адаптеры)
RabbitMQ clients (внутренние адаптеры)

-------------------------------------------------------------------------------------------------------------------------------

КАК РАБОТАТЬ НА GIT
1. Создать свою ветку
bashgit checkout -b feature/order-service  # Разработчик A
git checkout -b feature/kitchen-worker # Разработчик B
2. Работать только в своих файлах
3. Общие папки - согласовывать

-------------------------------------------------------------------------------------------------------------------------------

КОММИТЫ
feat - новый функционал
fix - исправление багов
docs - документация
style - форматирование (не влияет на код)
refactor - рефакторинг без новых фич
test - тесты
chore - maintenance задачи (например gofumpt)