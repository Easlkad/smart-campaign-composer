// Command api serves the HTTP API used by the web application.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/health"
	"smart-campaign-composer/internal/httpapi"
	"smart-campaign-composer/internal/llm/budget"
	"smart-campaign-composer/internal/llm/claude"
	"smart-campaign-composer/internal/llm/mock"
	"smart-campaign-composer/internal/metrics"
	"smart-campaign-composer/internal/postgres"
	"smart-campaign-composer/internal/process"
	"smart-campaign-composer/internal/redisstate"
)

// mockPieceDelay makes the mock's text appear gradually, like a real answer.
const mockPieceDelay = 30 * time.Millisecond

// maxConnections is enough for 50 editors at once: their slow questions are
// shared and cached, and the other ones are short.
const maxConnections = 10

func main() { process.Main(run) }

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadAPI(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, maxConnections)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()

	registry := metrics.NewRegistry()
	metrics.RegisterBacklog(registry, postgres.NewMessages(pool))

	shared := redisstate.NewClient(cfg.RedisAddr)
	defer shared.Close()
	unmeasured, modelName := newModel(cfg, metrics.NewTokens(registry), redisstate.NewLLMCalls(shared), logger)
	model := metrics.NewLLM(registry, unmeasured)
	logger.Info("llm selected", "llm", modelName)

	accounts, err := account.NewService(postgres.NewUsers(pool))
	if err != nil {
		return fmt.Errorf("prepare accounts: %w", err)
	}
	segments := postgres.NewSegments(pool)
	campaigns := postgres.NewCampaigns(pool)
	facts := redisstate.NewContentFacts(shared, segments, logger)
	texts := compose.NewContentComposer(model, facts, cfg.TrustedSites, cfg.Languages)
	audience := compose.NewAudienceCounter(segments, cfg.Languages)
	planner := compose.NewEditPlanner(model, facts, cfg.Languages)
	router := httpapi.NewRouter(httpapi.Dependencies{
		Health:        map[string]health.Check{"postgres": pool.Ping},
		Accounts:      accounts,
		SecureCookies: cfg.SecureCookies,
		Segments:      compose.NewSegmentComposer(model, segments),
		Audience:      audience,
		Vocabulary:    segments,
		Content:       texts,
		Campaigns:     campaign.NewService(campaigns, segments, cfg.TrustedSites, cfg.Languages),
		Editor:        campaign.NewEditor(campaigns, planner, compose.NewEditWriter(model, texts), audience),
		Progress:      redisstate.NewProgressCache(shared, campaigns, logger),
		Reports:       postgres.NewReports(pool),
		Stopping:      ctx.Done(),
		LLMName:       modelName,
		Metrics:       registry,
		Logger:        logger,
		Sites:         cfg.TrustedSites,
		Languages:     cfg.Languages,
	})
	return process.Serve(ctx, cfg.HTTPAddr, router, logger)
}

// newModel falls back to the mock, so the application runs without an API key.
func newModel(cfg config.API, usage claude.UsageRecorder, calls budget.Counter, logger *slog.Logger) (metrics.Model, string) {
	if cfg.AnthropicAPIKey == "" {
		return mock.Model{PieceDelay: mockPieceDelay}, "mock"
	}
	paid := claude.New(cfg.AnthropicAPIKey, cfg.AnthropicModel, usage, logger)
	return budget.Limit(paid, calls, cfg.LLMCallsPerHour), cfg.AnthropicModel
}
