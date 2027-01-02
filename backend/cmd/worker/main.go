// Command worker sends the messages of approved campaigns. Any number of
// workers can run at the same time.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"

	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/health"
	"smart-campaign-composer/internal/metrics"
	"smart-campaign-composer/internal/postgres"
	"smart-campaign-composer/internal/process"
	"smart-campaign-composer/internal/provider"
	"smart-campaign-composer/internal/redisstate"
)

// messagesPerSecond applies to each channel, for all workers together. The
// provider allows 100. The margin absorbs delays on the network and the small
// ones that the worker itself allows (TurnTolerance), which can push the
// messages of one second closer together.
const messagesPerSecond = 95

// maxConnections is small, because there may be many workers. Two are enough
// for the full speed. With a single one, messages miss their turn.
const maxConnections = 4

func main() { process.Main(run) }

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadWorker(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, maxConnections)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()

	// The worker starts without Redis too. It sends nothing until Redis is back.
	shared := redisstate.NewClient(cfg.RedisAddr)
	defer shared.Close()

	registry := metrics.NewRegistry()
	worker := delivery.NewWorker(
		metrics.NewQueue(registry, postgres.NewMessages(pool)),
		metrics.NewProvider(registry, provider.NewClient(cfg.ProviderURL)),
		metrics.NewLimiter(registry, redisstate.NewLimiter(shared, messagesPerSecond)),
		metrics.NewBreaker(registry, redisstate.NewBreaker(shared, redisstate.DefaultBreakerSettings)),
		delivery.Options{Idempotent: cfg.ProviderIdempotent, MessagesPerSecond: messagesPerSecond, TrustedSites: cfg.TrustedSites},
		logger,
	)
	logger.Info("worker started", "provider_idempotent", cfg.ProviderIdempotent, "trusted_sites", cfg.TrustedSites)
	err = runWithStatus(ctx, worker, cfg.HTTPAddr, newStatusHandler(pool, shared, registry, logger), logger)
	logger.Info("worker stopped")
	return err
}

// runWithStatus also ends the worker when its status server fails: nobody
// could see how such a worker is doing.
func runWithStatus(ctx context.Context, worker *delivery.Worker, addr string, status http.Handler, logger *slog.Logger) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	var working sync.WaitGroup
	working.Go(func() { worker.Run(ctx) })
	err := process.Serve(ctx, addr, status, logger)
	stop()
	working.Wait()
	return err
}

func newStatusHandler(pool *pgxpool.Pool, shared *redis.Client, registry *prometheus.Registry, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", health.Live)
	mux.HandleFunc("GET /health/ready", health.Ready(map[string]health.Check{
		"postgres": pool.Ping,
		"redis":    func(ctx context.Context) error { return shared.Ping(ctx).Err() },
	}, logger))
	mux.Handle("GET /metrics", metrics.Handler(registry, logger))
	return mux
}
