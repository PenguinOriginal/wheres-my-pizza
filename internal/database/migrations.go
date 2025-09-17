package database

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed ../../migrations/*.sql
var migrationFiles embed.FS

// Migration represents a database migration
type Migration struct {
	Version  string
	Filename string
	Content  string
	Checksum string
}

// MigrationRunner handles database migrations
type MigrationRunner struct {
	pool   *pgxpool.Pool
	logger Logger
}

// Logger interface for migration logging
type Logger interface {
	Info(msg string, fields ...any)
	Error(msg string, fields ...any)
	Warn(msg string, fields ...any)
}

// NewMigrationRunner creates a new migration runner
func NewMigrationRunner(pool *pgxpool.Pool, logger Logger) *MigrationRunner {
	return &MigrationRunner{
		pool:   pool,
		logger: logger,
	}
}

// RunMigrations executes all pending migrations
func (mr *MigrationRunner) RunMigrations(ctx context.Context) error {
	mr.logger.Info("Starting database migrations")

	// Ensure schema_migrations table exists
	if err := mr.ensureMigrationsTable(ctx); err != nil {
		return fmt.Errorf("failed to create migrations table: %w", err)
	}

	// Load all migration files
	migrations, err := mr.loadMigrations()
	if err != nil {
		return fmt.Errorf("failed to load migrations: %w", err)
	}

	// Get applied migrations
	appliedMigrations, err := mr.getAppliedMigrations(ctx)
	if err != nil {
		return fmt.Errorf("failed to get applied migrations: %w", err)
	}

	// Find pending migrations
	pendingMigrations := mr.findPendingMigrations(migrations, appliedMigrations)

	if len(pendingMigrations) == 0 {
		mr.logger.Info("No pending migrations found")
		return nil
	}

	mr.logger.Info("Found pending migrations", "count", len(pendingMigrations))

	// Execute pending migrations
	for _, migration := range pendingMigrations {
		if err := mr.executeMigration(ctx, migration); err != nil {
			return fmt.Errorf("failed to execute migration %s: %w", migration.Version, err)
		}
	}

	mr.logger.Info("All migrations completed successfully")
	return nil
}

// ensureMigrationsTable creates the schema_migrations table if it doesn't exist
func (mr *MigrationRunner) ensureMigrationsTable(ctx context.Context) error {
	query := `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			"version"    TEXT        PRIMARY KEY,
			"applied_at" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			"checksum"   TEXT        NOT NULL
		);

		CREATE INDEX IF NOT EXISTS "idx_schema_migrations_applied_at"
		ON schema_migrations ("applied_at");
	`

	_, err := mr.pool.Exec(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to create schema_migrations table: %w", err)
	}

	return nil
}

// loadMigrations loads all migration files from embedded filesystem
func (mr *MigrationRunner) loadMigrations() ([]Migration, error) {
	var migrations []Migration

	err := fs.WalkDir(migrationFiles, "migrations", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || !strings.HasSuffix(path, ".sql") {
			return nil
		}

		filename := filepath.Base(path)
		version := mr.extractVersionFromFilename(filename)

		content, err := migrationFiles.ReadFile(path)
		if err != nil {
			return fmt.Errorf("failed to read migration file %s: %w", filename, err)
		}

		checksum := mr.calculateChecksum(content)

		migrations = append(migrations, Migration{
			Version:  version,
			Filename: filename,
			Content:  string(content),
			Checksum: checksum,
		})

		return nil
	})

	if err != nil {
		return nil, err
	}

	// Sort migrations by version
	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Version < migrations[j].Version
	})

	return migrations, nil
}

// extractVersionFromFilename extracts version from migration filename
func (mr *MigrationRunner) extractVersionFromFilename(filename string) string {
	// Extract version from filename like "001_create_orders_table.sql"
	parts := strings.SplitN(filename, "_", 2)
	if len(parts) > 0 {
		return parts[0]
	}
	return filename
}

// calculateChecksum calculates SHA256 checksum of content
func (mr *MigrationRunner) calculateChecksum(content []byte) string {
	hash := sha256.Sum256(content)
	return fmt.Sprintf("%x", hash)
}

// getAppliedMigrations retrieves list of already applied migrations
func (mr *MigrationRunner) getAppliedMigrations(ctx context.Context) (map[string]string, error) {
	query := `SELECT version, checksum FROM schema_migrations ORDER BY applied_at`

	rows, err := mr.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query applied migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]string)
	for rows.Next() {
		var version, checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			return nil, fmt.Errorf("failed to scan migration row: %w", err)
		}
		applied[version] = checksum
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating migration rows: %w", err)
	}

	return applied, nil
}

// findPendingMigrations compares available migrations with applied ones
func (mr *MigrationRunner) findPendingMigrations(migrations []Migration, applied map[string]string) []Migration {
	var pending []Migration

	for _, migration := range migrations {
		appliedChecksum, exists := applied[migration.Version]

		if !exists {
			// Migration not applied yet
			pending = append(pending, migration)
		} else if appliedChecksum != migration.Checksum {
			// Migration file changed after being applied - this is dangerous
			mr.logger.Warn("Migration checksum mismatch",
				"version", migration.Version,
				"applied_checksum", appliedChecksum,
				"current_checksum", migration.Checksum)
		}
	}

	return pending
}

// executeMigration runs a single migration within a transaction
func (mr *MigrationRunner) executeMigration(ctx context.Context, migration Migration) error {
	mr.logger.Info("Executing migration", "version", migration.Version, "filename", migration.Filename)

	// Start transaction
	tx, err := mr.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// Execute migration SQL
	_, err = tx.Exec(ctx, migration.Content)
	if err != nil {
		return fmt.Errorf("failed to execute migration SQL: %w", err)
	}

	// Record migration as applied
	recordQuery := `
		INSERT INTO schema_migrations (version, applied_at, checksum)
		VALUES ($1, $2, $3)
	`
	_, err = tx.Exec(ctx, recordQuery, migration.Version, time.Now(), migration.Checksum)
	if err != nil {
		return fmt.Errorf("failed to record migration: %w", err)
	}

	// Commit transaction
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit migration transaction: %w", err)
	}

	mr.logger.Info("Migration completed successfully", "version", migration.Version)
	return nil
}

// GetMigrationStatus returns the current migration status
func (mr *MigrationRunner) GetMigrationStatus(ctx context.Context) (map[string]interface{}, error) {
	// Load all migration files
	migrations, err := mr.loadMigrations()
	if err != nil {
		return nil, fmt.Errorf("failed to load migrations: %w", err)
	}

	// Get applied migrations
	appliedMigrations, err := mr.getAppliedMigrations(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get applied migrations: %w", err)
	}

	// Find pending migrations
	pendingMigrations := mr.findPendingMigrations(migrations, appliedMigrations)

	status := map[string]interface{}{
		"total_migrations":   len(migrations),
		"applied_migrations": len(appliedMigrations),
		"pending_migrations": len(pendingMigrations),
		"pending_versions":   make([]string, len(pendingMigrations)),
	}

	for i, migration := range pendingMigrations {
		status["pending_versions"].([]string)[i] = migration.Version
	}

	return status, nil
}
