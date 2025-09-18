-- Скрипт для сброса неудачной миграции
-- Выполните это в PostgreSQL если нужно пересоздать миграции

-- Удаляем записи о миграциях (опционально)
-- DELETE FROM schema_migrations WHERE filename = '006_create_views_and_optimizations.sql';

-- Или полный сброс всех миграций (ВНИМАНИЕ: удалит все данные!)
-- DROP TABLE IF EXISTS schema_migrations CASCADE;
-- DROP TABLE IF EXISTS workers CASCADE;
-- DROP TABLE IF EXISTS order_status_log CASCADE;
-- DROP TABLE IF EXISTS order_items CASCADE;
-- DROP TABLE IF EXISTS orders CASCADE;

-- Для мягкого сброса только последней миграции:
DELETE FROM schema_migrations WHERE filename = '006_create_views_and_optimizations.sql';

-- Удаляем возможные артефакты из неудачной миграции
DROP VIEW IF EXISTS order_details CASCADE;
DROP VIEW IF EXISTS order_history CASCADE;
DROP VIEW IF EXISTS worker_stats CASCADE;
DROP VIEW IF EXISTS queue_status CASCADE;
DROP FUNCTION IF EXISTS get_processing_stats(DATE, DATE) CASCADE;
DROP FUNCTION IF EXISTS cleanup_old_orders(INTEGER) CASCADE;

DROP INDEX IF EXISTS idx_orders_date_status;
DROP INDEX IF EXISTS idx_order_status_log_worker_date;
DROP INDEX IF EXISTS idx_orders_queue_processing;
DROP INDEX IF EXISTS idx_orders_active;
DROP INDEX IF EXISTS idx_orders_number_prefix;