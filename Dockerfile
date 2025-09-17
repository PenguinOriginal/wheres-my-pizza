# Этап сборки
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Копируем go.mod и go.sum
COPY go.mod go.sum ./

# Скачиваем зависимости
RUN go mod download

# Копируем всё приложение
COPY . .

# Собираем бинарь
RUN CGO_ENABLED=0 GOOS=linux go build -o wheres-my-pizza .

# Этап выполнения
FROM alpine:latest

# Для корректного времени и SSL
RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

# Копируем бинарь из builder
COPY --from=builder /app/wheres-my-pizza .

# Создаём не-root пользователя
RUN adduser -D -s /bin/sh appuser
USER appuser

# Запускаем сервис
CMD ["./wheres-my-pizza"]
