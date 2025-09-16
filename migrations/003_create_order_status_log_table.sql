-- Migration: Create order_status_log table
-- Description: Audit trail for order lifecycle tracking

CREATE TABLE IF NOT EXISTS order_status_log (
    "id"          SERIAL        PRIMARY KEY,
    "created_at"  TIMESTAMPTZ   NOT NULL    DEFAULT NOW(),
    "order_id"    INTEGER       NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    "status"      TEXT          NOT NULL CHECK (status IN ('received', 'cooking', 'ready', 'completed', 'cancelled')),
    "changed_by"  TEXT          NOT NULL,
    "changed_at"  TIMESTAMPTZ   DEFAULT CURRENT_TIMESTAMP,
    "notes"       TEXT
);

-- Create index on order_id for fast order history lookups
CREATE INDEX IF NOT EXISTS "idx_order_status_log_order_id" ON order_status_log ("order_id");

-- Create index on status for filtering by status changes
CREATE INDEX IF NOT EXISTS "idx_order_status_log_status" ON order_status_log ("status");

-- Create index on changed_at for chronological queries
CREATE INDEX IF NOT EXISTS "idx_order_status_log_changed_at" ON order_status_log ("changed_at");

-- Create composite index for order history queries (order_id + changed_at)
CREATE INDEX IF NOT EXISTS "idx_order_status_log_history" ON order_status_log ("order_id", "changed_at" DESC);

-- Create index on changed_by for worker activity tracking
CREATE INDEX IF NOT EXISTS "idx_order_status_log_changed_by" ON order_status_log ("changed_by");

-- Comments for documentation
COMMENT ON TABLE order_status_log IS 'Audit trail of all order status changes';
COMMENT ON COLUMN order_status_log."order_id" IS 'Foreign key reference to the order';
COMMENT ON COLUMN order_status_log."status" IS 'The status the order was changed to';
COMMENT ON COLUMN order_status_log."changed_by" IS 'Service or worker that made the status change';
COMMENT ON COLUMN order_status_log."changed_at" IS 'Timestamp when the status change occurred';
COMMENT ON COLUMN order_status_log."notes" IS 'Optional notes about the status change';