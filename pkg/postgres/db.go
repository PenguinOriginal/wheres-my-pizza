package postgres

import (
	"context"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"wheres-my-pizza/config"

	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	Pool *pgxpool.Pool
	cfg  config.DatabaseConfig
}

func connectWithRetry(ctx context.Context, cfg config.DatabaseConfig) (*pgxpool.Pool, error) {
	// Формируем строку подключения к базе данных PostgreSQL используя параметры из конфигурации.
	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s",
		cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Database,
	)

	// Настраиваем пул соединений с базой данных.
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to parse connection string: %w", err)
	}

	// Устанавливаем параметры пула соединений.
	poolConfig.MaxConns = 10                   // Максимальное количество соединений в пуле.
	poolConfig.MinConns = 2                    // Минимальное количество соединений в пуле.
	poolConfig.HealthCheckPeriod = time.Minute // Период проверки здоровья соединений.
	poolConfig.MaxConnLifetime = time.Hour     // Максимальное время жизни соединения.

	var pool *pgxpool.Pool
	var lastErr error

	// Пытаемся подключиться до 5 раз с задержкой между попытками.
	for i := 0; i < 5; i++ {
		// Создаем пул соединений.
		pool, err = pgxpool.NewWithConfig(ctx, poolConfig)
		if err == nil {
			// Проверяем соединение с базой данных.
			if err = pool.Ping(ctx); err == nil {
				return pool, nil
			}
			pool.Close()
		}

		lastErr = err
		if i < 4 { // Не ждем после последней попытки
			time.Sleep(time.Second * time.Duration(i+1)) // Увеличивающаяся задержка: 1s, 2s, 3s, 4s
		}
	}

	return nil, fmt.Errorf("failed to connect after 5 attempts: %w", lastErr)
}

// New создает новое подключение к базе данных PostgreSQL с использованием параметров из конфигурации
func New(ctx context.Context, cfg config.DatabaseConfig) (*DB, error) {
	pool, err := connectWithRetry(ctx, cfg)
	if err != nil {
		return nil, err
	}

	return &DB{Pool: pool, cfg: cfg}, nil
}

func (d *DB) Close() {
	if d.Pool != nil {
		d.Pool.Close()
	}
}

// Reconnect переподключается к базе данных используя сохраненную конфигурацию
func (d *DB) Reconnect(ctx context.Context) error {
	// Закрываем текущее соединение, если оно существует
	if d.Pool != nil {
		d.Pool.Close()
	}

	pool, err := connectWithRetry(ctx, d.cfg)
	if err != nil {
		return err
	}

	d.Pool = pool
	return nil
}

// RunMigrations выполняет миграции базы данных, применяя все SQL файлы из указанной директории
func (d *DB) RunMigrations(ctx context.Context, migrationsDir string) error {
	// Создаем таблицу для отслеживания примененных миграций, если она еще не существует
	_, err := d.Pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			id serial PRIMARY KEY,
			filename text UNIQUE NOT NULL,
			applied_at timestamptz NOT NULL DEFAULT now()
		)
	`)
	if err != nil {
		return fmt.Errorf("failed to create schema_migrations table: %w", err)
	}

	// Читаем все файлы из директории миграций
	files, err := ioutil.ReadDir(migrationsDir)
	if err != nil {
		return fmt.Errorf("failed to read migrations directory: %w", err)
	}

	// Фильтруем только файлы с расширением .up.sql и сортируем их по имени
	var sqlFiles []string
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".up.sql") {
			sqlFiles = append(sqlFiles, f.Name())
		}
	}
	sort.Strings(sqlFiles)

	// Применяем каждую миграцию, если она еще не была применена
	for _, fname := range sqlFiles {
		var exists bool
		err = d.Pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE filename=$1)", fname).Scan(&exists)
		if err != nil {
			return fmt.Errorf("failed to check migration status: %w", err)
		}

		// Если миграция уже была применена, пропускаем ее
		if exists {
			continue
		}

		// Читаем и выполняем SQL из файла миграции
		path := filepath.Join(migrationsDir, fname)
		sqlBytes, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("failed to read migration file: %w", err)
		}

		// Пропускаем пустые файлы
		query := string(sqlBytes)
		if strings.TrimSpace(query) == "" {
			continue
		}
		// Выполняем SQL запрос
		_, err = d.Pool.Exec(ctx, query)
		if err != nil {
			return fmt.Errorf("failed to execute migration: %w", err)
		}
		// Записываем информацию о примененной миграции в таблицу schema_migrations
		_, err = d.Pool.Exec(ctx, "INSERT INTO schema_migrations (filename) VALUES ($1)", fname)
		if err != nil {
			return fmt.Errorf("failed to record migration: %w", err)
		}
	}

	return nil
}
