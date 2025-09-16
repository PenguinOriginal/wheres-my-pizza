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

ПРО ФАЙЛОВУЮ СТРУКТУРУ ПРОЕКТА