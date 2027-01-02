// Command seed fills an empty database with fake customers and exits. It also
// prepares the demo users, or disables them where nobody wants them.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/postgres"
	"smart-campaign-composer/internal/process"
	"smart-campaign-composer/internal/seed"
)

const (
	randomSeed    = 2026
	customerCount = 5000
)

func main() { process.Main(run) }

func run(ctx context.Context, logger *slog.Logger) error {
	databaseURL, err := config.DatabaseURL(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	pool, err := postgres.Connect(ctx, databaseURL, 1)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()

	wantsDemo, err := config.WantsDemoUsers(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := postgres.NewUsers(pool).PrepareDemo(ctx, wantsDemo); err != nil {
		return fmt.Errorf("prepare demo users: %w", err)
	}
	logger.Info("demo users prepared", "active", wantsDemo)

	dataset := seed.Generate(randomSeed, time.Now(), customerCount)
	inserted, err := postgres.InsertSeed(ctx, pool, dataset)
	if err != nil {
		return fmt.Errorf("insert seed: %w", err)
	}
	if !inserted {
		filled, err := postgres.FillSeedLanguages(ctx, pool, customerCount)
		if err != nil {
			return err
		}
		logger.Info("seed skipped, database already has customers", "languages_filled", filled)
		return nil
	}
	logger.Info("seed inserted", "customers", len(dataset.Customers), "orders", len(dataset.Orders))
	return nil
}
