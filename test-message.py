import pika
import json

# Install pika: pip install pika

connection = pika.BlockingConnection(pika.ConnectionParameters('localhost'))
channel = connection.channel()

# Declare exchange
channel.exchange_declare(exchange='orders_exchange', exchange_type='direct', durable=True)

# Message for order
message = {
    "order_number": "ORD_20250919_001",
    "order_type": "dine_in",
    "priority": 2,
    "table_number": 5
}

# Send message
channel.basic_publish(
    exchange='orders_exchange',
    routing_key='order.dine_in.2',
    body=json.dumps(message),
    properties=pika.BasicProperties(delivery_mode=2)
)

print("Order sent!")
connection.close()