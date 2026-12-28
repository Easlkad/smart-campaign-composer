// Command migrate brings the database schema up to date and exits.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/postgres"
	"smart-campaign-composer/internal/process"
)

func main() { process.Main(run) }

func run(ctx context.Context, logger *slog.Logger) error {
	databaseURL, err := config.DatabaseURL(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	migrator, err := postgres.NewMigrator(databaseURL)
	if err != nil {
		return err
	}
	defer migrator.Close()

	applied, err := migrator.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	for _, migration := range applied {
		logger.Info("migration applied", "file", migration.Source.Path, "duration", migration.Duration.String())
	}
	logger.Info("schema is up to date", "applied", len(applied))
	return nil
}
