-- Migration: Create order_items table
-- Description: Store individual items associated with each order

CREATE TABLE IF NOT EXISTS order_items (
    "id"          SERIAL        PRIMARY KEY,
    "created_at"  TIMESTAMPTZ   NOT NULL    DEFAULT NOW(),
    "order_id"    INTEGER       NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    "name"        TEXT          NOT NULL,
    "quantity"    INTEGER       NOT NULL CHECK (quantity > 0),
    "price"       DECIMAL(8,2)  NOT NULL CHECK (price > 0)
);

-- Create index on order_id for fast order item lookups
CREATE INDEX IF NOT EXISTS "idx_order_items_order_id" ON order_items ("order_id");

-- Create index on created_at for chronological queries
CREATE INDEX IF NOT EXISTS "idx_order_items_created_at" ON order_items ("created_at");

-- Create composite index for order items with name for analytics
CREATE INDEX IF NOT EXISTS "idx_order_items_name_created" ON order_items ("name", "created_at");

-- Comments for documentation
COMMENT ON TABLE order_items IS 'Individual items that make up an order';
COMMENT ON COLUMN order_items."order_id" IS 'Foreign key reference to the parent order';
COMMENT ON COLUMN order_items."name" IS 'Name of the menu item ordered';
COMMENT ON COLUMN order_items."quantity" IS 'Number of this item ordered (1-10 per requirements)';
COMMENT ON COLUMN order_items."price" IS 'Price per unit of this item at time of order';