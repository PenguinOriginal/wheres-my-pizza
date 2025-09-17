-- Migration: Create schema_migrations tracking table
-- Description: Tracks which migrations have been applied to the database

CREATE TABLE IF NOT EXISTS schema_migrations (
    "version"    TEXT        PRIMARY KEY,
    "applied_at" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    "checksum"   TEXT        NOT NULL
);

-- Create index on applied_at for chronological queries
CREATE INDEX IF NOT EXISTS "idx_schema_migrations_applied_at" ON schema_migrations ("applied_at");

-- Comments for documentation
COMMENT ON TABLE schema_migrations IS 'Tracks which database migrations have been applied';
COMMENT ON COLUMN schema_migrations."version" IS 'Migration version/filename (e.g., 001_create_orders_table)';
COMMENT ON COLUMN schema_migrations."applied_at" IS 'Timestamp when migration was applied';
COMMENT ON COLUMN schema_migrations."checksum" IS 'SHA256 checksum of migration file content for integrity verification';