// Package httpapi exposes the application over HTTP.
package httpapi

import (
	"log/slog"
	"net/http"
)

// Dependencies are the application services behind the endpoints.
type Dependencies struct {
	Database  Pinger
	Segments  SegmentComposer
	Audience  AudienceCounter
	Content   ContentComposer
	Campaigns CampaignService
	Progress  ProgressReader
	// Stopping is closed when the process is about to end.
	Stopping <-chan struct{}
	// LLMName tells users whether answers come from a real model or the mock.
	LLMName string
	Logger  *slog.Logger
}

// NewRouter wires every endpoint of the api process.
func NewRouter(deps Dependencies) http.Handler {
	segments := segmentHandler{composer: deps.Segments, audience: deps.Audience, logger: deps.Logger}
	content := contentHandler{composer: deps.Content, logger: deps.Logger}
	campaigns := campaignHandler{service: deps.Campaigns, logger: deps.Logger}
	progress := progressHandler{reader: deps.Progress, stopping: deps.Stopping, logger: deps.Logger}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)
	mux.HandleFunc("GET /health/ready", handleReady(deps.Database, deps.Logger))
	mux.HandleFunc("GET /info", handleInfo(deps.LLMName))
	mux.HandleFunc("POST /segments/compose", segments.compose)
	mux.HandleFunc("POST /segments/audience", segments.countAudience)
	mux.HandleFunc("POST /content/compose", content.compose)
	mux.HandleFunc("POST /content/check", content.check)
	mux.HandleFunc("POST /campaigns", campaigns.create)
	mux.HandleFunc("GET /campaigns/{id}", campaigns.get)
	mux.HandleFunc("PUT /campaigns/{id}", campaigns.update)
	mux.HandleFunc("POST /campaigns/{id}/approve", campaigns.approve)
	mux.HandleFunc("GET /campaigns/{id}/progress", progress.stream)
	return mux
}

func handleInfo(llmName string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"llm": llmName})
	}
}
