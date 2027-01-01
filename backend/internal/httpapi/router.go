// Package httpapi exposes the application over HTTP.
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/examples"
	"smart-campaign-composer/internal/health"
	"smart-campaign-composer/internal/metrics"
)

// Dependencies are the application services behind the endpoints.
type Dependencies struct {
	// Health checks what the api cannot work without.
	Health   map[string]health.Check
	Segments SegmentComposer
	Audience AudienceCounter
	// Vocabulary lists what the marketer can choose from when editing a rule.
	Vocabulary compose.VocabularySource
	Content    ContentComposer
	Campaigns  CampaignService
	Progress   ProgressReader
	// Stopping is closed when the process is about to end.
	Stopping <-chan struct{}
	// LLMName tells users whether answers come from a real model or the mock.
	LLMName string
	// Sites are shown to marketers, who may link only to them.
	Sites   content.Sites
	Metrics *prometheus.Registry
	Logger  *slog.Logger
}

// NewRouter wires every endpoint of the api process.
func NewRouter(deps Dependencies) http.Handler {
	segments := segmentHandler{composer: deps.Segments, audience: deps.Audience, vocabulary: deps.Vocabulary, logger: deps.Logger}
	texts := contentHandler{composer: deps.Content, campaigns: deps.Campaigns, logger: deps.Logger}
	campaigns := campaignHandler{service: deps.Campaigns, logger: deps.Logger}
	progress := progressHandler{reader: deps.Progress, stopping: deps.Stopping, logger: deps.Logger}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", health.Live)
	mux.HandleFunc("GET /health/ready", health.Ready(deps.Health, deps.Logger))
	mux.Handle("GET /metrics", metrics.Handler(deps.Metrics, deps.Logger))
	mux.HandleFunc("GET /info", handleInfo(deps.LLMName, deps.Sites))
	mux.HandleFunc("POST /segments/compose", segments.compose)
	mux.HandleFunc("POST /segments/audience", segments.countAudience)
	mux.HandleFunc("POST /segments/edit", segments.edit)
	mux.HandleFunc("POST /segments/readings", segments.listReadings)
	mux.HandleFunc("GET /segments/vocabulary", segments.listVocabulary)
	mux.HandleFunc("POST /content/compose", texts.compose)
	mux.HandleFunc("POST /content/check", texts.check)
	mux.HandleFunc("POST /campaigns", campaigns.create)
	mux.HandleFunc("GET /campaigns", campaigns.list)
	mux.HandleFunc("GET /campaigns/{id}", campaigns.get)
	mux.HandleFunc("PUT /campaigns/{id}", campaigns.update)
	mux.HandleFunc("POST /campaigns/{id}/approve", campaigns.approve)
	mux.HandleFunc("POST /campaigns/{id}/stop", campaigns.stop)
	mux.HandleFunc("GET /campaigns/{id}/variants", campaigns.countVariants)
	mux.HandleFunc("GET /campaigns/{id}/progress", progress.stream)
	return metrics.MeasureHTTP(deps.Metrics, mux)
}

type info struct {
	LLM      string           `json:"llm"`
	Examples []examples.Brief `json:"examples"`
	// TrustedSites is empty when messages may not contain links.
	TrustedSites []string `json:"trusted_sites"`
}

func handleInfo(llmName string, sites content.Sites) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, info{LLM: llmName, Examples: examples.Briefs, TrustedSites: append([]string{}, sites...)})
	}
}
