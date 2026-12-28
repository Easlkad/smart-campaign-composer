// Command api serves the HTTP API used by the web application.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/httpapi"
	"smart-campaign-composer/internal/llm/claude"
	"smart-campaign-composer/internal/llm/mock"
	"smart-campaign-composer/internal/postgres"
	"smart-campaign-composer/internal/process"
)

const (
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 10 * time.Second

	// mockPieceDelay makes the mock's text appear gradually, like a real answer.
	mockPieceDelay = 30 * time.Millisecond
)

func main() { process.Main(run) }

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadAPI(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()

	model, modelName := newModel(cfg, logger)
	logger.Info("llm selected", "llm", modelName)

	segments := postgres.NewSegments(pool)
	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.NewRouter(httpapi.Dependencies{
			Database:  pool,
			Segments:  compose.NewSegmentComposer(model, segments),
			Audience:  compose.NewAudienceCounter(segments),
			Content:   compose.NewContentComposer(model, segments),
			Campaigns: campaign.NewService(postgres.NewCampaigns(pool), segments),
			LLMName:   modelName,
			Logger:    logger,
		}),
		ReadHeaderTimeout: readHeaderTimeout,
	}
	return serve(ctx, server, logger)
}

// campaignModel writes every part of a campaign.
type campaignModel interface {
	compose.SegmentModel
	compose.ContentModel
}

// newModel falls back to the mock, so the application runs without an API key.
func newModel(cfg config.API, logger *slog.Logger) (campaignModel, string) {
	if cfg.AnthropicAPIKey == "" {
		return mock.Model{PieceDelay: mockPieceDelay}, "mock"
	}
	return claude.New(cfg.AnthropicAPIKey, cfg.AnthropicModel, logger), cfg.AnthropicModel
}

// serve blocks until the server fails or ctx is cancelled, then lets
// open requests finish within shutdownTimeout.
func serve(ctx context.Context, server *http.Server, logger *slog.Logger) error {
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.ListenAndServe() }()
	logger.Info("api listening", "addr", server.Addr)

	select {
	case err := <-serverErr:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}

	logger.Info("api shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serverErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}
