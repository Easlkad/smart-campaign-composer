package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// notDeleted belongs in every query that looks for customers c to contact or
// to count.
const notDeleted = "c.deleted_at IS NULL"

var ErrCustomerNotFound = errors.New("customer not found")

type Customers struct {
	pool *pgxpool.Pool
}

func NewCustomers(pool *pgxpool.Pool) *Customers {
	return &Customers{pool: pool}
}

// Delete removes the personal data of a customer and withdraws the consents.
// The row itself stays, because messages and orders refer to it. Repeating it
// changes nothing and returns false.
func (c *Customers) Delete(ctx context.Context, id string) (bool, error) {
	var customerID pgtype.UUID
	if err := customerID.Scan(id); err != nil {
		return false, ErrCustomerNotFound
	}

	deleted := false
	err := pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		var err error
		if deleted, err = clearCustomer(ctx, tx, customerID); err != nil || !deleted {
			return err
		}
		const withdraw = `
			UPDATE channel_consents SET granted = false, updated_at = now()
			WHERE customer_id = $1 AND granted`
		_, err = tx.Exec(ctx, withdraw, customerID)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("delete customer: %w", err)
	}
	return deleted, nil
}

// clearCustomer returns false when the customer was deleted before.
func clearCustomer(ctx context.Context, tx pgx.Tx, id pgtype.UUID) (bool, error) {
	const query = `
		UPDATE customers
		SET first_name = '', last_name = '', city = '', language = NULL,
			email = 'deleted:' || id, phone = 'deleted:' || id, deleted_at = now()
		WHERE id = $1 AND deleted_at IS NULL`
	cleared, err := tx.Exec(ctx, query, id)
	if err != nil || cleared.RowsAffected() > 0 {
		return err == nil, err
	}

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE id = $1)`, id).Scan(&exists); err != nil {
		return false, err
	}
	if !exists {
		return false, ErrCustomerNotFound
	}
	return false, nil
}
