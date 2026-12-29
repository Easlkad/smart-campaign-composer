package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestInfoNamesTheModelAndTheExamples(t *testing.T) {
	router := NewRouter(Dependencies{Metrics: prometheus.NewRegistry(), LLMName: "mock", Logger: slog.New(slog.DiscardHandler)})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/info", nil))
	for _, part := range []string{`"llm":"mock"`, `"examples":[{"title":`} {
		if !strings.Contains(response.Body.String(), part) {
			t.Errorf("got %s without %s", response.Body, part)
		}
	}
}
