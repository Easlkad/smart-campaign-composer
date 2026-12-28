// Command migrate brings the database schema up to date and exits.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/postgres"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("migration failed", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
