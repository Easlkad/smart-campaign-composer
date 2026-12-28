package postgres

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/seed"
)

func TestInsertSeedFillsOnlyAnEmptyDatabase(t *testing.T) {
	pool := newTestPool(t)
	dataset := seed.Generate(1, time.Now(), 100)

	inserted, err := InsertSeed(t.Context(), pool, dataset)
	if err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if !inserted {
		t.Error("first insert was skipped")
	}

	insertedAgain, err := InsertSeed(t.Context(), pool, seed.Generate(2, time.Now(), 50))
	if err != nil {
		t.Fatalf("second insert: %v", err)
	}
	if insertedAgain {
		t.Error("second insert was not skipped")
	}

	assertRowCount(t, pool, "customers", len(dataset.Customers))
	assertRowCount(t, pool, "channel_consents", len(dataset.Consents))
	assertRowCount(t, pool, "products", len(dataset.Products))
	assertRowCount(t, pool, "carts", len(dataset.Carts))
	assertRowCount(t, pool, "cart_items", len(dataset.CartItems))
	assertRowCount(t, pool, "orders", len(dataset.Orders))
	assertRowCount(t, pool, "order_items", len(dataset.OrderItems))
}

func assertRowCount(t *testing.T, pool *pgxpool.Pool, table string, want int) {
	t.Helper()
	var got int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&got); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	if got != want {
		t.Errorf("%s has %d rows, want %d", table, got, want)
	}
}
