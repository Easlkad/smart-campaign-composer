package metrics

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/delivery"
)

// expectMetrics looks for lines in the text that Prometheus would read.
func expectMetrics(t *testing.T, registry *prometheus.Registry, lines ...string) {
	t.Helper()
	response := httptest.NewRecorder()
	Handler(registry, slog.New(slog.DiscardHandler)).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, line := range lines {
		if !strings.Contains(response.Body.String(), "\n"+line+"\n") {
			t.Errorf("missing %s", line)
		}
	}
	if t.Failed() {
		for line := range strings.Lines(response.Body.String()) {
			if strings.HasPrefix(line, namespace) {
				t.Log(line)
			}
		}
	}
}

type fakeQueue struct {
	delivery.Queue
	finishErr error
}

func (fakeQueue) Claim(context.Context, delivery.Channel, int) (delivery.Batch, error) {
	return delivery.Batch{Skipped: []string{delivery.ReasonNoConsent, delivery.ReasonNoConsent}}, nil
}

func (q fakeQueue) Finish(context.Context, delivery.Message, delivery.Result) error {
	return q.finishErr
}

func (fakeQueue) Recover(context.Context, bool) (int, error) { return 3, nil }

func (fakeQueue) CancelStopped(context.Context) (int, error) { return 5, nil }

func (fakeQueue) CountFinished(context.Context) (int, error) { return 0, nil }
func (fakeQueue) CountOutcomes(context.Context) (int, error) { return 0, nil }

func TestQueueMetrics(t *testing.T) {
	registry := prometheus.NewRegistry()
	queue := NewQueue(registry, fakeQueue{})
	sms := delivery.Message{Channel: delivery.SMS}

	queue.Claim(t.Context(), delivery.Email, 10)
	queue.Finish(t.Context(), sms, delivery.Result{Status: delivery.Sent})
	queue.Finish(t.Context(), sms, delivery.Result{Status: delivery.Pending, Reason: delivery.ReasonThrottled})
	queue.Recover(t.Context(), true)
	queue.CancelStopped(t.Context())

	expectMetrics(t, registry,
		`campaign_message_results_total{channel="email",reason="no_consent",result="skipped"} 2`,
		`campaign_message_results_total{channel="sms",reason="",result="sent"} 1`,
		`campaign_message_results_total{channel="sms",reason="throttled",result="retry"} 1`,
		`campaign_messages_recovered_total 3`,
		`campaign_messages_cancelled_total 5`)
}

func TestUnsavedResultsAreNotCounted(t *testing.T) {
	registry := prometheus.NewRegistry()
	queue := NewQueue(registry, fakeQueue{finishErr: errors.New("no database")})
	if err := queue.Finish(t.Context(), delivery.Message{Channel: delivery.SMS}, delivery.Result{Status: delivery.Sent}); err == nil {
		t.Error("the error was hidden")
	}
	expectMetrics(t, registry, `campaign_message_results_total{channel="sms",reason="",result="sent"} 0`)
}

type fakeProvider struct{}

func (fakeProvider) Send(context.Context, delivery.Letter) delivery.Outcome {
	return delivery.Outcome{Kind: delivery.Throttled}
}

type fakeBreaker struct{ delivery.Breaker }

func (fakeBreaker) Report(_ context.Context, _ delivery.Channel, healthy bool, _ time.Duration) (time.Duration, error) {
	if healthy {
		return 0, nil
	}
	return time.Second, nil
}

func TestProviderMetrics(t *testing.T) {
	registry := prometheus.NewRegistry()
	NewProvider(registry, fakeProvider{}).Send(t.Context(), delivery.Letter{Channel: delivery.SMS})
	breaker := NewBreaker(registry, fakeBreaker{})
	breaker.Report(t.Context(), delivery.SMS, true, 0)
	breaker.Report(t.Context(), delivery.SMS, false, 0)

	expectMetrics(t, registry,
		`campaign_provider_request_duration_seconds_count{channel="sms",outcome="throttled"} 1`,
		`campaign_channel_stops_total{channel="sms"} 1`)
}

type fakeBacklog struct{ err error }

func (b fakeBacklog) Backlog(context.Context) (map[delivery.Channel]delivery.Backlog, error) {
	return map[delivery.Channel]delivery.Backlog{delivery.SMS: {Preparing: 9, SetAside: 2, Due: 7, Later: 4, Delay: 90 * time.Second}}, b.err
}

func TestBacklogMetrics(t *testing.T) {
	registry := prometheus.NewRegistry()
	RegisterBacklog(registry, fakeBacklog{})
	expectMetrics(t, registry, `campaign_queue_messages{channel="sms",state="preparing"} 9`, `campaign_queue_messages{channel="sms",state="set_aside"} 2`, `campaign_queue_messages{channel="sms",state="due"} 7`,
		`campaign_queue_messages{channel="sms",state="later"} 4`, `campaign_queue_delay_seconds{channel="sms"} 90`)
}

func TestOtherMetricsSurviveABrokenBacklog(t *testing.T) {
	registry := prometheus.NewRegistry()
	RegisterBacklog(registry, fakeBacklog{err: errors.New("no database")})
	NewTokens(registry).AddTokens(120, 30)
	expectMetrics(t, registry,
		`campaign_llm_tokens_total{direction="input"} 120`, `campaign_llm_tokens_total{direction="output"} 30`)
}

type fakeModel struct{ err error }

func (m fakeModel) ProposeSegment(context.Context, compose.SegmentRequest) ([]byte, error) {
	return nil, m.err
}

func (m fakeModel) PlanEdit(context.Context, compose.EditRequest) ([]byte, error) { return nil, m.err }

func (m fakeModel) RewriteText(_ context.Context, _ compose.RewriteRequest, onPiece func(string) error) error {
	return errors.Join(onPiece("a"), m.err)
}

func (m fakeModel) WriteContent(_ context.Context, _ compose.ContentRequest, onPiece func(string) error) error {
	return errors.Join(onPiece("a"), onPiece("b"), m.err)
}

func TestLLMMetrics(t *testing.T) {
	registry := prometheus.NewRegistry()
	model := NewLLM(registry, fakeModel{err: compose.ErrRefused})
	var text string
	model.ProposeSegment(t.Context(), compose.SegmentRequest{})
	model.WriteContent(t.Context(), compose.ContentRequest{}, func(piece string) error { text += piece; return nil })

	model.PlanEdit(t.Context(), compose.EditRequest{})
	model.RewriteText(t.Context(), compose.RewriteRequest{}, func(string) error { return nil })

	if text != "ab" {
		t.Errorf("got text %q, want ab", text)
	}
	expectMetrics(t, registry,
		`campaign_llm_request_duration_seconds_count{result="refused",task="segment"} 1`,
		`campaign_llm_request_duration_seconds_count{result="refused",task="content"} 1`,
		`campaign_llm_request_duration_seconds_count{result="refused",task="edit"} 1`,
		`campaign_llm_request_duration_seconds_count{result="refused",task="rewrite"} 1`,
		`campaign_llm_first_text_seconds_count 2`)
}

func TestHTTPMetrics(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /campaigns/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("flush: %v", err)
		}
	})
	registry := prometheus.NewRegistry()
	handler := MeasureHTTP(registry, mux)
	for _, path := range []string{"/campaigns/1", "/campaigns/2", "/stream", "/unknown/a", "/unknown/b"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	expectMetrics(t, registry,
		`campaign_http_requests_total{route="GET /campaigns/{id}",status="404"} 2`,
		`campaign_http_requests_total{route="GET /stream",status="200"} 1`,
		`campaign_http_requests_total{route="none",status="404"} 2`,
		`campaign_http_request_duration_seconds_count{route="GET /campaigns/{id}"} 2`)
	if families, _ := registry.Gather(); strings.Contains(families[0].String(), "/stream") {
		t.Error("the duration of a stream was measured")
	}
}

// Prometheus cannot tell a counter that appears with its first event from one
// that had that value all along.
func TestCountersStartAtZero(t *testing.T) {
	registry := prometheus.NewRegistry()
	NewQueue(registry, nil)
	NewProvider(registry, nil)
	NewBreaker(registry, nil)
	NewLLM(registry, nil)
	NewTokens(registry)

	expectMetrics(t, registry,
		`campaign_message_results_total{channel="sms",reason="",result="sent"} 0`,
		`campaign_message_results_total{channel="email",reason="rejected",result="failed"} 0`,
		`campaign_message_results_total{channel="sms",reason="throttled",result="retry"} 0`,
		`campaign_provider_request_duration_seconds_count{channel="sms",outcome="no_answer"} 0`,
		`campaign_provider_request_duration_seconds_count{channel="email",outcome="unauthorized"} 0`,
		`campaign_llm_request_duration_seconds_count{result="answered",task="segment"} 0`,
		`campaign_llm_tokens_total{direction="input"} 0`,
		`campaign_channel_stops_total{channel="sms"} 0`,
		`campaign_channel_stops_total{channel="email"} 0`,
		`campaign_llm_request_duration_seconds_count{result="unavailable",task="segment"} 0`,
		`campaign_llm_request_duration_seconds_count{result="limited",task="content"} 0`,
	)
}
