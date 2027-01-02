package postgres

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
)

// newTestMigrator connects to the disposable test database, whose tables
// the tests in this package drop freely.
func newTestMigrator(t *testing.T) *goose.Provider {
	t.Helper()
	migrator, err := NewMigrator(testDatabaseURL(t))
	if err != nil {
		t.Fatalf("create migrator: %v", err)
	}
	t.Cleanup(func() { migrator.Close() })
	return migrator
}

// newTestPool returns a pool for a freshly migrated, empty database.
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	migrator := newTestMigrator(t)
	if _, err := migrator.DownTo(t.Context(), 0); err != nil {
		t.Fatalf("roll back migrations: %v", err)
	}
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	pool, err := Connect(t.Context(), testDatabaseURL(t), 10)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	return databaseURL
}
