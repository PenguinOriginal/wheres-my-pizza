#!/bin/bash

echo "🔧 Testing database connection..."

# Проверяем, запущен ли PostgreSQL
echo "📡 Checking if PostgreSQL is running on localhost:5432..."
if ! nc -z localhost 5432 2>/dev/null; then
    echo "❌ PostgreSQL is not running on localhost:5432"
    echo "💡 Try running: docker-compose up -d"
    exit 1
fi
echo "✅ PostgreSQL is responding on localhost:5432"

# Проверяем, запущен ли RabbitMQ
echo "📡 Checking if RabbitMQ is running on localhost:5672..."
if ! nc -z localhost 5672 2>/dev/null; then
    echo "❌ RabbitMQ is not running on localhost:5672"
    echo "💡 Try running: docker-compose up -d"
    exit 1
fi
echo "✅ RabbitMQ is responding on localhost:5672"

# Проверяем переменные окружения
echo "🔍 Checking environment variables..."
echo "POSTGRES_HOST=${POSTGRES_HOST:-localhost}"
echo "POSTGRES_PORT=${POSTGRES_PORT:-5432}"
echo "POSTGRES_USER=${POSTGRES_USER:-restaurant_user}"
echo "POSTGRES_DB=${POSTGRES_DB:-restaurant_db}"

# Пробуем подключиться к БД напрямую
echo "🔗 Testing direct database connection..."
export PGPASSWORD="${POSTGRES_PASSWORD:-restaurant_pass}"
if psql -h "${POSTGRES_HOST:-localhost}" -p "${POSTGRES_PORT:-5432}" -U "${POSTGRES_USER:-restaurant_user}" -d "${POSTGRES_DB:-restaurant_db}" -c "SELECT 1;" >/dev/null 2>&1; then
    echo "✅ Direct database connection successful"
else
    echo "❌ Direct database connection failed"
    echo "💡 Make sure PostgreSQL is running and credentials are correct"
fi

echo "🎯 Testing our application..."
./restaurant-system --mode=migrate