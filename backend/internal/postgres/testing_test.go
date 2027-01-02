package postgres

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"

	"smart-campaign-composer/internal/account"
)

// testUser does everything for which the tests need no particular user.
const testUser account.UserID = "00000000-0000-7000-8000-0000000000aa"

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
	// A rollback keeps the users, so those of the last test are still here.
	execute(t, pool, `
		DELETE FROM sessions; DELETE FROM users;
		INSERT INTO users (id, username, name, role, password_hash) VALUES ('`+string(testUser)+`', 'tester', 'Tess Tester', 'approver', '')`)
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
