import pika
import json

# Install pika: pip install pika

connection = pika.BlockingConnection(pika.ConnectionParameters('localhost'))
channel = connection.channel()

# Message for order
message = {
    "order_number": "ORD_20250919_001",
    "order_type": "dine_in",
    "priority": 2,
    "table_number": 5
}

# Send message to correct exchange with correct routing key
channel.basic_publish(
    exchange='orders_topic',  # Правильный exchange
    routing_key='kitchen.dine_in.2',  # Правильный routing key для dine_in
    body=json.dumps(message),
    properties=pika.BasicProperties(delivery_mode=2)
)

print("Order sent to orders_topic with routing_key: kitchen.dine_in.2")
connection.close()