-- Migration: Create views and additional optimizations
-- Description: Performance views and helper functions for common queries

-- View for complete order information with items
CREATE OR REPLACE VIEW order_details AS
SELECT
    o.id,
    o.number,
    o.customer_name,
    o.type,
    o.table_number,
    o.delivery_address,
    o.total_amount,
    o.priority,
    o.status,
    o.processed_by,
    o.created_at,
    o.updated_at,
    o.completed_at,
    COALESCE(
        JSON_AGG(
            JSON_BUILD_OBJECT(
                'id', oi.id,
                'name', oi.name,
                'quantity', oi.quantity,
                'price', oi.price
            ) ORDER BY oi.id
        ) FILTER (WHERE oi.id IS NOT NULL),
        '[]'::json
    ) AS items
FROM orders o
LEFT JOIN order_items oi ON o.id = oi.order_id
GROUP BY o.id, o.number, o.customer_name, o.type, o.table_number,
         o.delivery_address, o.total_amount, o.priority, o.status,
         o.processed_by, o.created_at, o.updated_at, o.completed_at;

-- View for order history with status changes
CREATE OR REPLACE VIEW order_history AS
SELECT
    o.id AS order_id,
    o.number AS order_number,
    o.customer_name,
    osl.status,
    osl.changed_by,
    osl.changed_at,
    osl.notes,
    LAG(osl.status) OVER (PARTITION BY o.id ORDER BY osl.changed_at) AS previous_status
FROM orders o
JOIN order_status_log osl ON o.id = osl.order_id
ORDER BY o.id, osl.changed_at;

-- View for worker performance statistics
CREATE OR REPLACE VIEW worker_stats AS
SELECT
    w.id,
    w.name,
    w.type,
    w.status,
    w.last_seen,
    w.orders_processed,
    w.created_at,
    -- Calculate orders processed today
    COALESCE(
        (SELECT COUNT(*)
         FROM order_status_log osl
         WHERE osl.changed_by = w.name
         AND osl.status = 'ready'
         AND DATE(osl.changed_at) = CURRENT_DATE),
        0
    ) AS orders_today,
    -- Calculate average processing time (from received to ready)
    COALESCE(
        (SELECT AVG(
            EXTRACT(EPOCH FROM ready_log.changed_at - received_log.changed_at)
        )
         FROM order_status_log received_log
         JOIN order_status_log ready_log ON received_log.order_id = ready_log.order_id
         WHERE received_log.status = 'received'
         AND ready_log.status = 'ready'
         AND ready_log.changed_by = w.name
         AND DATE(ready_log.changed_at) = CURRENT_DATE),
        0
    ) AS avg_processing_time_seconds,
    -- Check if worker is considered online (last seen within 60 seconds)
    CASE
        WHEN w.status = 'online' AND w.last_seen > (NOW() - INTERVAL '60 seconds') THEN true
        ELSE false
    END AS is_online
FROM workers w;

-- View for queue monitoring (orders waiting to be processed)
CREATE OR REPLACE VIEW queue_status AS
SELECT
    o.type AS order_type,
    o.priority,
    COUNT(*) AS pending_orders,
    MIN(o.created_at) AS oldest_order_time,
    MAX(o.created_at) AS newest_order_time,
    AVG(EXTRACT(EPOCH FROM NOW() - o.created_at)) AS avg_wait_time_seconds
FROM orders o
WHERE o.status = 'received'
GROUP BY o.type, o.priority
ORDER BY o.priority DESC, o.type;

-- Function to get processing statistics for a date range
CREATE OR REPLACE FUNCTION get_processing_stats(
    start_date DATE DEFAULT CURRENT_DATE,
    end_date DATE DEFAULT CURRENT_DATE
)
RETURNS TABLE (
    date DATE,
    total_orders INTEGER,
    completed_orders INTEGER,
    avg_processing_time_minutes NUMERIC,
    orders_by_type JSON,
    orders_by_priority JSON
) AS $$
BEGIN
    RETURN QUERY
    SELECT
        DATE(o.created_at) AS date,
        COUNT(*)::INTEGER AS total_orders,
        COUNT(CASE WHEN o.status = 'completed' THEN 1 END)::INTEGER AS completed_orders,
        ROUND(
            AVG(
                CASE
                    WHEN o.completed_at IS NOT NULL THEN
                        EXTRACT(EPOCH FROM o.completed_at - o.created_at) / 60
                    ELSE NULL
                END
            ), 2
        ) AS avg_processing_time_minutes,
        JSON_OBJECT_AGG(o.type, type_count.count) AS orders_by_type,
        JSON_OBJECT_AGG(o.priority, priority_count.count) AS orders_by_priority
    FROM orders o
    CROSS JOIN LATERAL (
        SELECT COUNT(*) AS count
        FROM orders o2
        WHERE DATE(o2.created_at) = DATE(o.created_at)
        AND o2.type = o.type
    ) AS type_count
    CROSS JOIN LATERAL (
        SELECT COUNT(*) AS count
        FROM orders o3
        WHERE DATE(o3.created_at) = DATE(o.created_at)
        AND o3.priority = o.priority
    ) AS priority_count
    WHERE DATE(o.created_at) BETWEEN start_date AND end_date
    GROUP BY DATE(o.created_at)
    ORDER BY DATE(o.created_at);
END;
$$ LANGUAGE plpgsql;

-- Function to cleanup completed orders older than specified days
CREATE OR REPLACE FUNCTION cleanup_old_orders(days_to_keep INTEGER DEFAULT 30)
RETURNS INTEGER AS $$
DECLARE
    deleted_count INTEGER;
BEGIN
    -- Delete orders and related data (cascaded)
    DELETE FROM orders
    WHERE status IN ('completed', 'cancelled')
    AND created_at < (CURRENT_DATE - INTERVAL '1 day' * days_to_keep);

    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count;
END;
$$ LANGUAGE plpgsql;

-- Create additional performance indexes for common query patterns

-- Index for filtering orders by date and status (using cast instead of DATE function)
CREATE INDEX IF NOT EXISTS "idx_orders_date_status" ON orders (created_at::date, status);

-- Index for worker activity queries (using cast instead of DATE function)
CREATE INDEX IF NOT EXISTS "idx_order_status_log_worker_date" ON order_status_log (changed_by, changed_at::date);

-- Index for priority-based queue processing
CREATE INDEX IF NOT EXISTS "idx_orders_queue_processing" ON orders (status, priority DESC, created_at)
WHERE status IN ('received', 'cooking');

-- Partial index for active orders only
CREATE INDEX IF NOT EXISTS "idx_orders_active" ON orders (id, status, priority, created_at)
WHERE status IN ('received', 'cooking', 'ready');

-- Index for order number prefix searches (if needed)
CREATE INDEX IF NOT EXISTS "idx_orders_number_prefix" ON orders (number text_pattern_ops);

-- Comments for documentation
COMMENT ON VIEW order_details IS 'Complete order information including all items as JSON array';
COMMENT ON VIEW order_history IS 'Chronological history of all order status changes';
COMMENT ON VIEW worker_stats IS 'Worker performance statistics with real-time online status';
COMMENT ON VIEW queue_status IS 'Current queue status grouped by order type and priority';
COMMENT ON FUNCTION get_processing_stats(DATE, DATE) IS 'Get detailed processing statistics for date range';
COMMENT ON FUNCTION cleanup_old_orders(INTEGER) IS 'Remove old completed/cancelled orders to manage database size';