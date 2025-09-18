#!/usr/bin/env python3
"""
Простой скрипт для отправки тестового заказа в RabbitMQ
"""
import pika
import json
import sys

def send_order_message():
    # Подключение к RabbitMQ
    connection = pika.BlockingConnection(
        pika.ConnectionParameters('localhost', 5672, '/', pika.PlainCredentials('guest', 'guest'))
    )
    channel = connection.channel()

    # Объявляем exchange и queue (как в коде приложения)
    channel.exchange_declare(exchange='orders_exchange', exchange_type='direct', durable=True)

    # Читаем тестовое сообщение
    with open('test-order.json', 'r', encoding='utf-8') as f:
        order_data = json.load(f)

    # Отправляем сообщение
    routing_key = f"order.{order_data['order_type']}.{order_data['priority']}"

    channel.basic_publish(
        exchange='orders_exchange',
        routing_key=routing_key,
        body=json.dumps(order_data, ensure_ascii=False),
        properties=pika.BasicProperties(
            delivery_mode=2,  # Сделать сообщение persistent
            headers={'order_type': order_data['order_type']}
        )
    )

    print(f"✅ Отправлен заказ: {order_data['order_number']}")
    print(f"   Routing key: {routing_key}")
    print(f"   Тип: {order_data['order_type']}")
    print(f"   Приоритет: {order_data['priority']}")

    connection.close()

if __name__ == '__main__':
    try:
        send_order_message()
    except Exception as e:
        print(f"❌ Ошибка отправки: {e}")
        sys.exit(1)