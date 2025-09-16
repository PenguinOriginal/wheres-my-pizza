-- Migration: Create workers table
-- Description: Registry for kitchen workers with specializations and status tracking

CREATE TABLE IF NOT EXISTS workers (
    "id"                SERIAL      PRIMARY KEY,
    "created_at"        TIMESTAMPTZ NOT NULL    DEFAULT NOW(),
    "name"              TEXT        UNIQUE NOT NULL,
    "type"              TEXT        NOT NULL CHECK (type IN ('general', 'dine_in', 'takeout', 'delivery')),
    "status"            TEXT        DEFAULT 'online' CHECK (status IN ('online', 'offline')),
    "last_seen"         TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    "orders_processed"  INTEGER     DEFAULT 0 CHECK (orders_processed >= 0)
);

-- Create unique index on worker name for fast lookups and duplicate prevention
CREATE UNIQUE INDEX IF NOT EXISTS "idx_workers_name" ON workers ("name");

-- Create index on status for filtering online/offline workers
CREATE INDEX IF NOT EXISTS "idx_workers_status" ON workers ("status");

-- Create index on type for finding specialized workers
CREATE INDEX IF NOT EXISTS "idx_workers_type" ON workers ("type");

-- Create index on last_seen for heartbeat monitoring
CREATE INDEX IF NOT EXISTS "idx_workers_last_seen" ON workers ("last_seen");

-- Create composite index for finding available workers (status + type)
CREATE INDEX IF NOT EXISTS "idx_workers_availability" ON workers ("status", "type");

-- Create index on orders_processed for performance tracking
CREATE INDEX IF NOT EXISTS "idx_workers_orders_processed" ON workers ("orders_processed" DESC);

-- Function to update last_seen timestamp automatically
CREATE OR REPLACE FUNCTION update_worker_last_seen()
RETURNS TRIGGER AS $$
BEGIN
    -- Only update last_seen if status is being set to 'online' or orders_processed is incremented
    IF (NEW.status = 'online' AND OLD.status != 'online') OR
       (NEW.orders_processed > OLD.orders_processed) THEN
        NEW.last_seen = CURRENT_TIMESTAMP;
    END IF;
    RETURN NEW;
END;
$$ language 'plpgsql';

-- Trigger to automatically update last_seen on workers table
CREATE TRIGGER update_workers_last_seen
    BEFORE UPDATE ON workers
    FOR EACH ROW
    EXECUTE FUNCTION update_worker_last_seen();

-- Comments for documentation
COMMENT ON TABLE workers IS 'Registry of kitchen workers with their specializations and current status';
COMMENT ON COLUMN workers."name" IS 'Unique worker identifier (e.g., chef_mario)';
COMMENT ON COLUMN workers."type" IS 'Worker specialization: general, dine_in, takeout, or delivery';
COMMENT ON COLUMN workers."status" IS 'Current worker status: online or offline';
COMMENT ON COLUMN workers."last_seen" IS 'Timestamp of last heartbeat or activity';
COMMENT ON COLUMN workers."orders_processed" IS 'Total number of orders processed by this worker';