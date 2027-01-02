// Package postgres contains everything that talks to the database.
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect opens a connection pool and checks that the database answers. Every
// process says how many connections it needs at most, because Postgres accepts
// only 100 for all of them. The default of the pool grows with the processors
// of the machine, so nobody could tell how many processes fit.
func Connect(ctx context.Context, databaseURL string, maxConnections int32) (*pgxpool.Pool, error) {
	settings, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("read database url: %w", err)
	}
	settings.MaxConns = maxConnections
	pool, err := pgxpool.NewWithConfig(ctx, settings)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}
