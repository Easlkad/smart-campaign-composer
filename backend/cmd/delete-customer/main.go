// Command delete-customer removes the personal data of one customer and exits.
// It can be repeated safely.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/postgres"
	"smart-campaign-composer/internal/process"
	"smart-campaign-composer/internal/redisstate"
)

func main() { process.Main(run) }

func run(ctx context.Context, logger *slog.Logger) error {
	if len(os.Args) != 2 {
		return errors.New("usage: delete-customer customer-id")
	}
	id := os.Args[1]
	databaseURL, err := config.DatabaseURL(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	pool, err := postgres.Connect(ctx, databaseURL, 1)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()

	deleted, err := postgres.NewCustomers(pool).Delete(ctx, id)
	if err != nil {
		return err
	}
	forgetNames(ctx, os.Getenv("REDIS_ADDR"), logger)
	if !deleted {
		logger.Info("customer was deleted before, nothing changed", "customer_id", id)
		return nil
	}
	logger.Info("customer deleted", "customer_id", id)
	return nil
}

// forgetNames also runs for a customer who was deleted before, so repeating the
// command helps when Redis was down. The deletion itself never depends on it.
func forgetNames(ctx context.Context, redisAddr string, logger *slog.Logger) {
	client := redisstate.NewClient(redisAddr)
	defer client.Close()
	if err := redisstate.ForgetCustomers(ctx, client); err != nil {
		logger.Warn("the name may be shown in previews for another minute", "error", err)
	}
}
