// Command worker sends the messages of approved campaigns. Any number of
// workers can run at the same time.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/redis/go-redis/v9"

	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/postgres"
	"smart-campaign-composer/internal/process"
	"smart-campaign-composer/internal/provider"
	"smart-campaign-composer/internal/redisstate"
)

// messagesPerSecond applies to each channel, for all workers together. The
// provider allows 100. The margin absorbs delays on the network, which can
// push the messages of one second closer together.
const messagesPerSecond = 95

func main() { process.Main(run) }

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadWorker(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()

	// The worker starts without Redis too. It sends nothing until Redis is back.
	shared := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	defer shared.Close()

	worker := delivery.NewWorker(
		postgres.NewMessages(pool),
		provider.NewClient(cfg.ProviderURL),
		redisstate.NewLimiter(shared, messagesPerSecond),
		redisstate.NewBreaker(shared, redisstate.DefaultBreakerSettings),
		delivery.Options{Idempotent: cfg.ProviderIdempotent, MessagesPerSecond: messagesPerSecond},
		logger,
	)
	logger.Info("worker started", "provider_idempotent", cfg.ProviderIdempotent)
	worker.Run(ctx)
	logger.Info("worker stopped")
	return nil
}
