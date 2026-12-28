package postgres

import (
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver for database/sql
	"github.com/pressly/goose/v3"

	"smart-campaign-composer/migrations"
)

// NewMigrator prepares the embedded schema migrations for the given database.
// The caller must close the returned provider.
func NewMigrator(databaseURL string) (*goose.Provider, error) {
	// goose works with database/sql, so it cannot share the pgx pool.
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	return migrator, nil
}
