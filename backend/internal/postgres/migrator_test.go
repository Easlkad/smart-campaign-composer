package postgres

import "testing"

func TestMigrationsApplyAndRollBack(t *testing.T) {
	migrator := newTestMigrator(t)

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
