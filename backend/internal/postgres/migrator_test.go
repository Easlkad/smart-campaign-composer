package postgres

import (
	"os"
	"testing"
)

// The database is disposable: this test drops every table in it.
func TestMigrationsApplyAndRollBack(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	migrator, err := NewMigrator(databaseURL)
	if err != nil {
		t.Fatalf("create migrator: %v", err)
	}
	defer migrator.Close()

	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	if _, err := migrator.DownTo(t.Context(), 0); err != nil {
		t.Fatalf("roll back migrations: %v", err)
	}
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatalf("apply migrations again after rollback: %v", err)
	}
}
