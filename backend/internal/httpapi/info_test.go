package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/content"
)

func TestInfoNamesTheModelTheExamplesAndTheTrustedSites(t *testing.T) {
	router := signedInRouter(Dependencies{Metrics: prometheus.NewRegistry(), LLMName: "mock", Sites: content.Sites{"magaza.example"}, Languages: content.Languages{"tr", "fr"}, Logger: slog.New(slog.DiscardHandler)})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/info", nil))
	for _, part := range []string{`"llm":"mock"`, `"examples":[{"title":`, `"trusted_sites":["magaza.example"]`, `"languages":["tr","fr"]`} {
		if !strings.Contains(response.Body.String(), part) {
			t.Errorf("got %s without %s", response.Body, part)
		}
	}
}
