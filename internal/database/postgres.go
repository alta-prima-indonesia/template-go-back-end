// Package database opens the PostgreSQL pool and applies migrations.
package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/config"
)

// Pool lifetimes recycle connections after failovers and keep idle ones from
// pinning server memory.
const (
	maxConnLifetime   = 30 * time.Minute
	maxConnIdleTime   = 5 * time.Minute
	healthCheckPeriod = time.Minute
	pingTimeout       = 5 * time.Second
)

// Open parses cfg.URL, builds a pgx pool and pings it, so a bad DSN or an
// unreachable server fails at boot instead of on the first request.
func Open(ctx context.Context, cfg config.DB) (*pgxpool.Pool, error) {
	pc, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("database: parse DATABASE_URL: %w", err)
	}
	return OpenConfig(ctx, pc, cfg.MaxConns)
}

// OpenConfig is Open for a prepared pool config (tests set search_path on it).
func OpenConfig(ctx context.Context, pc *pgxpool.Config, maxConns int32) (*pgxpool.Pool, error) {
	pc.MaxConns = maxConns
	pc.MaxConnLifetime = maxConnLifetime
	pc.MaxConnIdleTime = maxConnIdleTime
	pc.HealthCheckPeriod = healthCheckPeriod

	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("database: new pool: %w", err)
	}
	pctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := pool.Ping(pctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database: ping: %w", err)
	}
	return pool, nil
}
