package database

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MigrationRunner handles database migrations
type MigrationRunner struct {
	db *pgxpool.Pool
}

// NewMigrationRunner creates a new migration runner
func NewMigrationRunner(db *pgxpool.Pool) *MigrationRunner {
	return &MigrationRunner{db: db}
}

// RunMigrations executes all pending migrations from the migrations directory
func (mr *MigrationRunner) RunMigrations(ctx context.Context, migrationsDir string) error {
	// Create schema_migrations table if it doesn't exist
	if err := mr.createMigrationsTable(ctx); err != nil {
		return fmt.Errorf("failed to create migrations table: %w", err)
	}

	// Get list of migration files
	migrationFiles, err := mr.getMigrationFiles(migrationsDir)
	if err != nil {
		return fmt.Errorf("failed to get migration files: %w", err)
	}

	// Get already applied migrations
	appliedMigrations, err := mr.getAppliedMigrations(ctx)
	if err != nil {
		return fmt.Errorf("failed to get applied migrations: %w", err)
	}

	// Execute pending migrations
	pendingCount := 0
	for _, filename := range migrationFiles {
		if appliedMigrations[filename] {
			continue
		}
		pendingCount++
	}

	if pendingCount == 0 {
		// Никаких миграций не нужно - молча завершаем
		return nil
	}

	fmt.Printf("🔄 Found %d pending migrations, applying...\n", pendingCount)

	for _, filename := range migrationFiles {
		if appliedMigrations[filename] {
			continue
		}

		fmt.Printf("  🔄 Applying %s...\n", filename)
		if err := mr.executeMigration(ctx, migrationsDir, filename); err != nil {
			return fmt.Errorf("failed to execute migration %s: %w", filename, err)
		}
		fmt.Printf("  ✅ Applied %s\n", filename)
	}

	fmt.Println("🎉 All migrations completed successfully!")
	return nil
}

// createMigrationsTable creates the schema_migrations table
func (mr *MigrationRunner) createMigrationsTable(ctx context.Context) error {
	query := `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename VARCHAR(255) PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`
	_, err := mr.db.Exec(ctx, query)
	return err
}

// getMigrationFiles returns sorted list of SQL migration files
func (mr *MigrationRunner) getMigrationFiles(migrationsDir string) ([]string, error) {
	var files []string

	err := filepath.WalkDir(migrationsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() && strings.HasSuffix(path, ".sql") {
			filename := filepath.Base(path)
			files = append(files, filename)
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	// Sort files to ensure proper order
	sort.Strings(files)
	return files, nil
}

// getAppliedMigrations returns a map of already applied migration filenames
func (mr *MigrationRunner) getAppliedMigrations(ctx context.Context) (map[string]bool, error) {
	applied := make(map[string]bool)

	rows, err := mr.db.Query(ctx, "SELECT filename FROM schema_migrations")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var filename string
		if err := rows.Scan(&filename); err != nil {
			return nil, err
		}
		applied[filename] = true
	}

	return applied, rows.Err()
}

// executeMigration executes a single migration file
func (mr *MigrationRunner) executeMigration(ctx context.Context, migrationsDir, filename string) error {
	// Read migration file
	content, err := mr.readMigrationFile(migrationsDir, filename)
	if err != nil {
		return err
	}

	// Execute migration in a transaction
	tx, err := mr.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Execute the migration SQL
	if _, err := tx.Exec(ctx, content); err != nil {
		return fmt.Errorf("failed to execute SQL: %w", err)
	}

	// Record migration as applied
	if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (filename) VALUES ($1)", filename); err != nil {
		return fmt.Errorf("failed to record migration: %w", err)
	}

	// Commit transaction
	return tx.Commit(ctx)
}

// readMigrationFile reads the content of a migration file
func (mr *MigrationRunner) readMigrationFile(migrationsDir, filename string) (string, error) {
	filePath := filepath.Join(migrationsDir, filename)
	content, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	return string(content), nil
}