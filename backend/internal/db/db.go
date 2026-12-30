// Package db owns the PostgreSQL connection pool and the transaction helper.
// Nothing outside internal/repository should import pgx directly.
package db

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	Pool *pgxpool.Pool
}

// parseConfig reads a connection string and removes what this driver cannot
// take.
//
// Neon's copy-paste string ends in "&channel_binding=require". This version of
// pgx does not know that option, so it forwards it to Postgres as a server
// setting, and Postgres refuses the connection with "unrecognized
// configuration parameter". The option only asks the client to verify the
// server during authentication, and sslmode=require still encrypts the link,
// so dropping it here turns a pasted string that fails into one that works.
func parseConfig(url string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	delete(cfg.ConnConfig.RuntimeParams, "channel_binding")
	return cfg, nil
}

// Connect opens the pool and verifies it before returning, so a bad
// DATABASE_URL fails at boot rather than on the first request.
func Connect(ctx context.Context, url string) (*DB, error) {
	cfg, err := parseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}

	// Neon's free tier is modest and the API is not write-heavy. These numbers
	// are deliberately small; raise them when the pool is actually the limit.
	//
	// MinConns is 0 on purpose. A pool that insists on one open connection
	// reconnects the moment Neon suspends an idle database, which wakes it
	// again, which keeps compute running around the clock and spends the
	// free plan's monthly hours in about four days. With 0, an idle database
	// stays asleep until a real request needs it.
	cfg.MaxConns = 10
	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		// Each Lambda copy answers one request at a time, and there can be
		// several copies, so each takes only what one request can use.
		cfg.MaxConns = 2
	}
	cfg.MinConns = 0
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.HealthCheckPeriod = time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &DB{Pool: pool}, nil
}

func (d *DB) Close() {
	if d.Pool != nil {
		d.Pool.Close()
	}
}

// Health is used by GET /health. It is deliberately short-timeout: a slow
// database should surface as unhealthy, not as a hanging request.
func (d *DB) Health(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return d.Pool.Ping(ctx)
}

// InTx runs fn inside a transaction, rolling back on any error or panic.
// Every write that touches more than one table goes through here.
func (d *DB) InTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
	}()

	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}
