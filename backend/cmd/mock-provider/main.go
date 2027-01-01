// Command mock-provider imitates an external SMS and email provider.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/mockprovider"
	"smart-campaign-composer/internal/process"
)

const (
	minLatency = 20 * time.Millisecond
	maxLatency = 200 * time.Millisecond
)

func main() { process.Main(run) }

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadMockProvider(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logger.Info("provider behaviour", "idempotent", cfg.Idempotent, "failures", cfg.Failures)

	handler := mockprovider.NewHandler(mockprovider.Options{
		Idempotent: cfg.Idempotent,
		Failures:   cfg.Failures,
		MinLatency: minLatency,
		MaxLatency: maxLatency,
	}, logger)
	return process.Serve(ctx, cfg.HTTPAddr, handler, logger)
}
