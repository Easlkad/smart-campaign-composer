package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/seed"
)

// InsertSeed stores the dataset in one transaction. It changes nothing and
// returns false when the database already has customers.
func InsertSeed(ctx context.Context, pool *pgxpool.Pool, dataset seed.Dataset) (bool, error) {
	inserted := false
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var hasCustomers bool
		err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM customers)").Scan(&hasCustomers)
		if err != nil {
			return fmt.Errorf("check existing customers: %w", err)
		}
		if hasCustomers {
			return nil
		}
		if err := copyDataset(ctx, tx, dataset); err != nil {
			return err
		}
		// Without fresh statistics the planner scans whole tables for every
		// customer, and segment queries take seconds until autovacuum runs.
		if _, err := tx.Exec(ctx, "ANALYZE"); err != nil {
			return fmt.Errorf("analyze: %w", err)
		}
		inserted = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return inserted, nil
}

// FillSeedLanguages is for a database that was seeded before customers had a
// language. It recognizes the fake customers by their phone and email, and
// never touches a language that is already known.
func FillSeedLanguages(ctx context.Context, pool *pgxpool.Pool, customerCount int) (int, error) {
	phones, languages := make([]string, customerCount), make([]string, customerCount)
	for i := range customerCount {
		phones[i], languages[i] = seed.PhoneOf(i+1), seed.LanguageOf(i+1)
	}
	const query = `
		UPDATE customers c SET language = fake.language
		FROM unnest($1::text[], $2::text[]) AS fake (phone, language)
		WHERE c.phone = fake.phone AND c.email LIKE '%@example.com' AND c.language IS NULL`

	filled, err := pool.Exec(ctx, query, phones, languages)
	if err != nil {
		return 0, fmt.Errorf("fill languages: %w", err)
	}
	return int(filled.RowsAffected()), nil
}

// copyDataset fills referenced tables before the tables that point to them.
func copyDataset(ctx context.Context, tx pgx.Tx, dataset seed.Dataset) error {
	if err := copyRows(ctx, tx, "customers",
		[]string{"id", "first_name", "last_name", "email", "phone", "city", "language", "created_at"},
		dataset.Customers, func(c seed.Customer) []any {
			return []any{c.ID, c.FirstName, c.LastName, c.Email, c.Phone, c.City, c.Language, c.CreatedAt}
		}); err != nil {
		return err
	}
	if err := copyRows(ctx, tx, "channel_consents",
		[]string{"customer_id", "channel", "granted", "updated_at"},
		dataset.Consents, func(c seed.Consent) []any {
			return []any{c.CustomerID, c.Channel, c.Granted, c.UpdatedAt}
		}); err != nil {
		return err
	}
	if err := copyRows(ctx, tx, "products",
		[]string{"id", "name", "category", "price_kurus"},
		dataset.Products, func(p seed.Product) []any {
			return []any{p.ID, p.Name, p.Category, p.PriceKurus}
		}); err != nil {
		return err
	}
	if err := copyRows(ctx, tx, "carts",
		[]string{"id", "customer_id", "created_at"},
		dataset.Carts, func(c seed.Cart) []any {
			return []any{c.ID, c.CustomerID, c.CreatedAt}
		}); err != nil {
		return err
	}
	if err := copyRows(ctx, tx, "cart_items",
		[]string{"cart_id", "product_id", "quantity", "added_at"},
		dataset.CartItems, func(i seed.CartItem) []any {
			return []any{i.CartID, i.ProductID, i.Quantity, i.AddedAt}
		}); err != nil {
		return err
	}
	if err := copyRows(ctx, tx, "orders",
		[]string{"id", "customer_id", "ordered_at"},
		dataset.Orders, func(o seed.Order) []any {
			return []any{o.ID, o.CustomerID, o.OrderedAt}
		}); err != nil {
		return err
	}
	return copyRows(ctx, tx, "order_items",
		[]string{"order_id", "product_id", "quantity", "unit_price_kurus"},
		dataset.OrderItems, func(i seed.OrderItem) []any {
			return []any{i.OrderID, i.ProductID, i.Quantity, i.UnitPriceKurus}
		})
}

func copyRows[T any](
	ctx context.Context, tx pgx.Tx, table string, columns []string, rows []T, values func(T) []any,
) error {
	source := pgx.CopyFromSlice(len(rows), func(i int) ([]any, error) {
		return values(rows[i]), nil
	})
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{table}, columns, source); err != nil {
		return fmt.Errorf("copy into %s: %w", table, err)
	}
	return nil
}
