-- Migration: Create orders table
-- Description: Main table for storing order details with status tracking

CREATE TABLE IF NOT EXISTS "orders" (
    "id"                SERIAL        PRIMARY KEY,
    "created_at"        TIMESTAMPTZ   NOT NULL    DEFAULT NOW(),
    "updated_at"        TIMESTAMPTZ   NOT NULL    DEFAULT NOW(),
    "number"            TEXT          UNIQUE NOT NULL,
    "customer_name"     TEXT          NOT NULL,
    "type"              TEXT          NOT NULL CHECK (type IN ('dine_in', 'takeout', 'delivery')),
    "table_number"      INTEGER,
    "delivery_address"  TEXT,
    "total_amount"      DECIMAL(10,2) NOT NULL,
    "priority"          INTEGER       DEFAULT 1,
    "status"            TEXT          DEFAULT 'received' CHECK (status IN ('received', 'cooking', 'ready', 'completed', 'cancelled')),
    "processed_by"      TEXT,
    "completed_at"      TIMESTAMPTZ
);

-- Create index on order number for fast lookups
CREATE INDEX IF NOT EXISTS "idx_orders_number" ON "orders" ("number");

-- Create index on status for filtering by status
CREATE INDEX IF NOT EXISTS "idx_orders_status" ON "orders" ("status");

-- Create index on created_at for date-based queries
CREATE INDEX IF NOT EXISTS "idx_orders_created_at" ON "orders" ("created_at");

-- Create index on priority for queue processing
CREATE INDEX IF NOT EXISTS "idx_orders_priority" ON "orders" ("priority" DESC);

-- Create composite index for worker processing (status + priority)
CREATE INDEX IF NOT EXISTS "idx_orders_processing" ON "orders" ("status", "priority" DESC);

-- Function to automatically update updated_at timestamp
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ language 'plpgsql';

-- Trigger to automatically update updated_at on orders table
CREATE TRIGGER update_orders_updated_at
    BEFORE UPDATE ON "orders"
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Comments for documentation
COMMENT ON TABLE "orders" IS 'Main table for storing restaurant orders';
COMMENT ON COLUMN "orders"."number" IS 'Unique order number in format ORD_YYYYMMDD_NNN';
COMMENT ON COLUMN "orders"."type" IS 'Order type: dine_in, takeout, or delivery';
COMMENT ON COLUMN "orders"."priority" IS 'Order priority: 1 (standard), 5 ($50-$100), 10 (>$100)';
COMMENT ON COLUMN "orders"."status" IS 'Current order status in the processing pipeline';