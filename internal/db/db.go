// Package db — подключение к PostgreSQL и проверка версии схемы.
package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MigrationsTable — таблица версий golang-migrate.
const MigrationsTable = "schema_migrations"

// Open создаёт пул соединений и проверяет, что база отвечает.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("разбор DATABASE_URL: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC" // все метки времени — в UTC
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("подключение к БД: %w", err)
	}
	return pool, nil
}

// Querier — общее для пула, соединения и транзакции.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ErrSchemaMismatch — версия схемы не совпадает с той, под которую собран бинарник.
var ErrSchemaMismatch = errors.New("версия схемы БД не совпадает")

// CheckSchema сверяет версию схемы с ожидаемой (NFR-M-2): API не стартует,
// если миграции не применены, применены более новые или последняя прервалась (dirty).
func CheckSchema(ctx context.Context, q Querier, want uint) error {
	var (
		version int64
		dirty   bool
	)
	err := q.QueryRow(ctx, "SELECT version, dirty FROM "+MigrationsTable+" LIMIT 1").Scan(&version, &dirty)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("%w: миграции не применялись, ожидается версия %d", ErrSchemaMismatch, want)
	case err != nil:
		return fmt.Errorf("чтение версии схемы: %w", err)
	case dirty:
		return fmt.Errorf("%w: миграция %d прервалась (dirty), нужен ручной разбор и migrate force", ErrSchemaMismatch, version)
	case version < 0 || uint64(version) != uint64(want):
		return fmt.Errorf("%w: в базе %d, ожидается %d", ErrSchemaMismatch, version, want)
	}
	return nil
}
