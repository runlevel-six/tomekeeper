// Package db owns the PostgreSQL connection pool and the schema migrations.
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open creates a connection pool and verifies it can reach the database.
//
// The pool is deliberately small. This service runs two workloads against one
// Postgres instance, and an oversized pool does not make a single-node
// database faster — it just moves the queue from the application, where it is
// visible and bounded, into the database, where it is neither.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parsing database URL: %w", err)
	}

	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 30 * time.Minute
	// Fail a connection attempt rather than hanging: a caller blocked forever
	// on connection acquisition is indistinguishable from a deadlock.
	cfg.ConnConfig.ConnectTimeout = 10 * time.Second

	// JIT off for every connection this application opens.
	//
	// Postgres compiles a query to machine code once its estimated cost passes
	// jit_above_cost, and the access-scoping predicate every reader query carries
	// (an OR of two EXISTS) inflates those estimates by two orders of magnitude.
	// So the queries a page is drawn from were all being compiled, and compiling
	// cost more than running: 44 ms of the unread list's 104 ms on a live archive,
	// 17 ms of the unread count's 44. JIT pays off for long analytical scans over
	// millions of rows; nothing this application runs is that, and the queries
	// that come closest are the ones a reader is waiting on.
	//
	// Set here rather than in postgresql.conf so it holds on any Postgres this is
	// pointed at, including a managed one whose configuration is not ours. Only
	// set when the URL has not chosen otherwise, so an operator can still turn it
	// back on with ?jit=on.
	if _, chosen := cfg.ConnConfig.RuntimeParams["jit"]; !chosen {
		cfg.ConnConfig.RuntimeParams["jit"] = "off"
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connecting to database: %w", err)
	}
	return pool, nil
}

// Ping reports whether the database is reachable. It backs the /readyz check.
func Ping(ctx context.Context, pool *pgxpool.Pool) error {
	return pool.Ping(ctx)
}
