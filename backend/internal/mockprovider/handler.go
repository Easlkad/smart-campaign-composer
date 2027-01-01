package mockprovider

import (
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"

	"smart-campaign-composer/internal/health"
)

const (
	idempotencyKeyHeader = "Idempotency-Key"
	maxBodyBytes         = 64 << 10
)

type message struct {
	Channel string `json:"channel"`
	To      string `json:"to"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
}

func (m message) valid() bool {
	return (m.Channel == "sms" || m.Channel == "email") && m.To != "" && m.Text != ""
}

// NewHandler serves the provider's API.
func NewHandler(options Options, logger *slog.Logger) http.Handler {
	return newHandler(options, rand.Float64, logger)
}

func newHandler(options Options, luck func() float64, logger *slog.Logger) http.Handler {
	h := &handler{provider: newProvider(options), luck: luck, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /messages", h.send)
	mux.HandleFunc("GET /stats", h.stats)
	mux.HandleFunc("GET /health/live", health.Live)
	return mux
}

type handler struct {
	provider *provider
	luck     func() float64
	logger   *slog.Logger
}

func (h *handler) send(w http.ResponseWriter, r *http.Request) {
	var msg message
	key := r.Header.Get(idempotencyKeyHeader)
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&msg)
	if err != nil || !msg.valid() || key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_message"})
		return
	}
	h.logger.DebugContext(r.Context(), "message arrives", "channel", msg.Channel)
	if !h.provider.withinLimit(msg.Channel) {
		respond(w, key, overLimit, h.luck())
		return
	}

	select {
	case <-r.Context().Done():
		return // The sender gave up before the message was processed.
	case <-time.After(h.provider.latency()):
	}
	respond(w, key, h.provider.process(key, h.luck()), h.luck())
}

func respond(w http.ResponseWriter, key string, outcome answer, luck float64) {
	switch outcome {
	case accepted:
		writeJSON(w, http.StatusAccepted, map[string]string{"id": "mock-" + key})
	case rejected:
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "recipient_rejected"})
	case overLimit, throttled:
		w.Header().Set("Retry-After", retryAfter(luck))
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many_requests"})
	case answerLost:
		// Closes the connection without an answer.
		panic(http.ErrAbortHandler)
	default:
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "temporarily_unavailable"})
	}
}

// retryAfter uses both forms that HTTP allows. A date has no fractions of a
// second, so the second one is added to never ask for no pause at all.
func retryAfter(luck float64) string {
	if luck < 0.5 {
		return time.Now().Add(2 * time.Second).UTC().Format(http.TimeFormat)
	}
	return "1"
}

func (h *handler) stats(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.provider.readStats())
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
