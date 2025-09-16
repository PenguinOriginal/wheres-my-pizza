-- Migration: Create order sequences table and helper functions
-- Description: Manages order number generation with daily reset (ORD_YYYYMMDD_NNN format)

-- Table to track daily order sequences
CREATE TABLE IF NOT EXISTS order_sequences (
    "id"           SERIAL      PRIMARY KEY,
    "date"         DATE        UNIQUE NOT NULL,
    "last_sequence" INTEGER    NOT NULL DEFAULT 0,
    "created_at"   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    "updated_at"   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Create unique index on date for fast daily sequence lookups
CREATE UNIQUE INDEX IF NOT EXISTS "idx_order_sequences_date" ON order_sequences ("date");

-- Create index on updated_at for cleanup queries
CREATE INDEX IF NOT EXISTS "idx_order_sequences_updated_at" ON order_sequences ("updated_at");

-- Function to get next order number for a given date
CREATE OR REPLACE FUNCTION get_next_order_number(order_date DATE DEFAULT CURRENT_DATE)
RETURNS TEXT AS $$
DECLARE
    next_seq INTEGER;
    order_number TEXT;
    date_str TEXT;
BEGIN
    -- Format date as YYYYMMDD
    date_str := TO_CHAR(order_date, 'YYYYMMDD');

    -- Get and increment the sequence for this date
    INSERT INTO order_sequences (date, last_sequence)
    VALUES (order_date, 1)
    ON CONFLICT (date)
    DO UPDATE SET
        last_sequence = order_sequences.last_sequence + 1,
        updated_at = NOW()
    RETURNING last_sequence INTO next_seq;

    -- Format as ORD_YYYYMMDD_NNN
    order_number := 'ORD_' || date_str || '_' || LPAD(next_seq::TEXT, 3, '0');

    RETURN order_number;
END;
$$ LANGUAGE plpgsql;

-- Function to reset sequences (for maintenance, not needed for daily reset as it's automatic)
CREATE OR REPLACE FUNCTION reset_order_sequence(reset_date DATE)
RETURNS VOID AS $$
BEGIN
    UPDATE order_sequences
    SET last_sequence = 0, updated_at = NOW()
    WHERE date = reset_date;

    -- If no record exists for this date, create one
    INSERT INTO order_sequences (date, last_sequence)
    VALUES (reset_date, 0)
    ON CONFLICT (date) DO NOTHING;
END;
$$ LANGUAGE plpgsql;

-- Function to clean up old sequences (optional maintenance)
CREATE OR REPLACE FUNCTION cleanup_old_sequences(days_to_keep INTEGER DEFAULT 90)
RETURNS INTEGER AS $$
DECLARE
    deleted_count INTEGER;
BEGIN
    DELETE FROM order_sequences
    WHERE date < CURRENT_DATE - INTERVAL '1 day' * days_to_keep;

    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count;
END;
$$ LANGUAGE plpgsql;

-- Trigger to automatically update updated_at timestamp
CREATE TRIGGER update_order_sequences_updated_at
    BEFORE UPDATE ON order_sequences
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Comments for documentation
COMMENT ON TABLE order_sequences IS 'Tracks daily order number sequences for generating unique order numbers';
COMMENT ON COLUMN order_sequences."date" IS 'Date for which this sequence applies';
COMMENT ON COLUMN order_sequences."last_sequence" IS 'Last sequence number used for this date';
COMMENT ON FUNCTION get_next_order_number(DATE) IS 'Thread-safe function to generate next order number in format ORD_YYYYMMDD_NNN';
COMMENT ON FUNCTION reset_order_sequence(DATE) IS 'Reset sequence for a specific date (maintenance function)';
COMMENT ON FUNCTION cleanup_old_sequences(INTEGER) IS 'Remove old sequence records to keep table size manageable';