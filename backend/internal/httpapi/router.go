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
	Accounts AccountService
	// SecureCookies needs HTTPS between the browser and the web server.
	SecureCookies bool
	Segments      SegmentComposer
	Audience      AudienceCounter
	// Vocabulary lists what the marketer can choose from when editing a rule.
	Vocabulary compose.VocabularySource
	Content    ContentComposer
	Campaigns  CampaignService
	Editor     CampaignEditor
	Progress   ProgressReader
	Reports    ReportReader
	// Stopping is closed when the process is about to end.
	Stopping <-chan struct{}
	// LLMName tells users whether answers come from a real model or the mock.
	LLMName string
	// Sites are shown to marketers, who may link only to them.
	Sites     content.Sites
	Languages content.Languages
	Metrics   *prometheus.Registry
	Logger    *slog.Logger
}

// NewRouter wires every endpoint of the api process.
func NewRouter(deps Dependencies) http.Handler {
	guard := guard{accounts: deps.Accounts, cookie: sessionCookie{secure: deps.SecureCookies}, logger: deps.Logger}
	mux := http.NewServeMux()
	for _, route := range listRoutes(deps) {
		mux.HandleFunc(route.pattern, guard.protect(route.access, route.handler))
	}
	return metrics.MeasureHTTP(deps.Metrics, limitBodyTime(refuseOtherSites(mux, deps.Logger)))
}

func listRoutes(deps Dependencies) []route {
	sessions := sessionHandler{accounts: deps.Accounts, cookie: sessionCookie{secure: deps.SecureCookies}, logger: deps.Logger}
	segments := segmentHandler{composer: deps.Segments, audience: deps.Audience, vocabulary: deps.Vocabulary, logger: deps.Logger}
	texts := contentHandler{composer: deps.Content, campaigns: deps.Campaigns, logger: deps.Logger}
	campaigns := campaignHandler{service: deps.Campaigns, logger: deps.Logger}
	reports := reportHandler{reader: deps.Reports, logger: deps.Logger}
	edits := editHandler{editor: deps.Editor, logger: deps.Logger}
	progress := progressHandler{reader: deps.Progress, stopping: deps.Stopping, logger: deps.Logger}

	return []route{
		{"GET /health/live", everybody, health.Live},
		{"GET /health/ready", everybody, health.Ready(deps.Health, deps.Logger)},
		{"GET /metrics", everybody, metrics.Handler(deps.Metrics, deps.Logger).ServeHTTP},
		{"POST /session", everybody, sessions.signIn},
		{"GET /session", unattended, sessions.show},
		{"DELETE /session", everybody, sessions.signOut},
		{"GET /info", signedIn, handleInfo(deps.LLMName, deps.Sites, deps.Languages)},
		{"POST /segments/compose", signedIn, segments.compose},
		{"POST /segments/audience", signedIn, segments.countAudience},
		{"POST /segments/edit", signedIn, segments.edit},
		{"POST /segments/readings", signedIn, segments.listReadings},
		{"GET /segments/vocabulary", signedIn, segments.listVocabulary},
		{"POST /content/compose", signedIn, texts.compose},
		{"POST /content/check", signedIn, texts.check},
		{"POST /campaigns", signedIn, campaigns.create},
		{"GET /campaigns", unattended, campaigns.list},
		{"GET /campaigns/search", unattended, campaigns.search},
		{"GET /campaigns/creators", signedIn, campaigns.listCreators},
		{"GET /campaigns/{id}", signedIn, campaigns.get},
		{"PUT /campaigns/{id}", signedIn, campaigns.update},
		{"GET /campaigns/{id}/history", signedIn, campaigns.history},
		{"GET /campaigns/{id}/revisions/{version}", signedIn, campaigns.revision},
		{"POST /campaigns/{id}/restore", signedIn, campaigns.restore},
		{"POST /campaigns/{id}/edits", signedIn, edits.propose},
		{"POST /campaigns/{id}/edits/accept", signedIn, campaigns.acceptProposal},
		{"POST /campaigns/{id}/request-approval", signedIn, campaigns.requestApproval},
		{"POST /campaigns/{id}/approve", approvers, campaigns.approve},
		{"POST /campaigns/{id}/stop", signedIn, campaigns.stop},
		{"GET /campaigns/{id}/variants", signedIn, campaigns.countVariants},
		{"GET /campaigns/{id}/progress", watching, progress.stream},
		{"GET /reports/now", signedIn, reports.now},
		{"GET /reports/summary", signedIn, reports.summary},
		{"GET /reports/campaigns", signedIn, reports.campaigns},
	}
}

type info struct {
	LLM      string           `json:"llm"`
	Examples []examples.Brief `json:"examples"`
	// TrustedSites is empty when messages may not contain links.
	TrustedSites []string `json:"trusted_sites"`
	// Languages are offered for the messages.
	Languages content.Languages `json:"languages"`
}

func handleInfo(llmName string, sites content.Sites, languages content.Languages) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, info{LLM: llmName, Examples: examples.Briefs, TrustedSites: append([]string{}, sites...), Languages: languages})
	}
}
