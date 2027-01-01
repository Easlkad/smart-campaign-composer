package mockprovider

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// Numbers that lead to each outcome, see chances.
const (
	luckyThrottled = 0.01
	luckyFailed    = 0.03
	luckyRejected  = 0.075
	luckyLost      = 0.085
	luckyAccepted  = 0.5
)

const sms = `{"channel":"sms","to":"+905550000000","text":"Selam"}`

// send returns the answer, or nil when the connection was closed instead.
func send(t *testing.T, handler http.Handler, key, body string) (response *httptest.ResponseRecorder) {
	t.Helper()
	defer func() {
		if reason := recover(); reason != nil {
			if err, ok := reason.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
				panic(reason)
			}
			response = nil
		}
	}()
	request := httptest.NewRequest(http.MethodPost, "/messages", strings.NewReader(body))
	request.Header.Set(idempotencyKeyHeader, key)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func readStats(t *testing.T, handler http.Handler) Stats {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/stats", nil))
	var stats Stats
	if err := json.Unmarshal(recorder.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	return stats
}

func TestOutcomes(t *testing.T) {
	tests := []struct {
		name       string
		luck       float64
		wantStatus int
		wantStats  Stats
	}{
		{"accepted", luckyAccepted, http.StatusAccepted, Stats{Delivered: 1}},
		{"rejected", luckyRejected, http.StatusUnprocessableEntity, Stats{Rejected: 1}},
		{"throttled", luckyThrottled, http.StatusTooManyRequests, Stats{Throttled: 1}},
		{"failed", luckyFailed, http.StatusServiceUnavailable, Stats{Failed: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := newHandler(Options{Failures: true}, func() float64 { return tt.luck }, slog.New(slog.DiscardHandler))
			response := send(t, handler, "a", sms)
			if response == nil || response.Code != tt.wantStatus {
				t.Fatalf("got %+v, want status %d", response, tt.wantStatus)
			}
			if hasHeader := response.Header().Get("Retry-After") != ""; hasHeader != (tt.luck == luckyThrottled) {
				t.Errorf("got Retry-After: %t", hasHeader)
			}
			if got := readStats(t, handler); got != tt.wantStats {
				t.Errorf("got %+v, want %+v", got, tt.wantStats)
			}
		})
	}
}

func TestRetryAfterHasBothForms(t *testing.T) {
	if got := retryAfter(0.5); got != "1" {
		t.Errorf("got %q, want seconds", got)
	}
	date, err := http.ParseTime(retryAfter(0.4))
	if pause := time.Until(date); err != nil || pause <= 0 || pause > 2*time.Second {
		t.Errorf("got a pause of %s, error %v", pause, err)
	}
}

func TestRepeatedKeyAfterALostAnswer(t *testing.T) {
	for name, tt := range map[string]struct {
		idempotent bool
		want       Stats
	}{
		"idempotent provider delivers once":  {true, Stats{Delivered: 1, Repeated: 1}},
		"other providers deliver once again": {false, Stats{Delivered: 2, DeliveredTwice: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			luck := luckyLost
			handler := newHandler(Options{Failures: true, Idempotent: tt.idempotent}, func() float64 { return luck }, slog.New(slog.DiscardHandler))

			if response := send(t, handler, "a", sms); response != nil {
				t.Fatalf("got answer %d, want none", response.Code)
			}
			luck = luckyAccepted
			if response := send(t, handler, "a", sms); response == nil || response.Code != http.StatusAccepted {
				t.Fatalf("got %+v, want an accepted message", response)
			}
			if got := readStats(t, handler); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAFailedMessageCanBeSentAgain(t *testing.T) {
	luck := luckyFailed
	handler := newHandler(Options{Failures: true, Idempotent: true}, func() float64 { return luck }, slog.New(slog.DiscardHandler))

	send(t, handler, "a", sms)
	luck = luckyAccepted
	if response := send(t, handler, "a", sms); response.Code != http.StatusAccepted {
		t.Errorf("got status %d, want %d", response.Code, http.StatusAccepted)
	}
}

func TestEachChannelHasItsOwnRateLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler := newHandler(Options{}, func() float64 { return luckyAccepted }, slog.New(slog.DiscardHandler))
		email := strings.Replace(sms, `"sms"`, `"email"`, 1)

		for range ratePerSecond {
			if response := send(t, handler, "a", sms); response.Code != http.StatusAccepted {
				t.Fatalf("got status %d below the limit", response.Code)
			}
		}
		if response := send(t, handler, "a", sms); response.Code != http.StatusTooManyRequests {
			t.Errorf("got status %d above the limit", response.Code)
		}
		if response := send(t, handler, "a", email); response.Code != http.StatusAccepted {
			t.Errorf("got status %d on the other channel", response.Code)
		}
		time.Sleep(time.Second)
		if response := send(t, handler, "a", sms); response.Code != http.StatusAccepted {
			t.Errorf("got status %d after a second", response.Code)
		}
		if got := readStats(t, handler).OverLimit; got != 1 {
			t.Errorf("got %d requests over the limit, want 1", got)
		}
	})
}

func TestInvalidMessagesAreNotProcessed(t *testing.T) {
	handler := newHandler(Options{}, func() float64 { return luckyAccepted }, slog.New(slog.DiscardHandler))
	for _, tt := range []struct{ key, body string }{
		{"", sms},
		{"a", "not json"},
		{"a", `{"channel":"fax","to":"1","text":"x"}`},
		{"a", `{"channel":"sms","to":"1","text":""}`},
	} {
		if response := send(t, handler, tt.key, tt.body); response.Code != http.StatusBadRequest {
			t.Errorf("key %q, body %s: got status %d", tt.key, tt.body, response.Code)
		}
	}
	if got := readStats(t, handler); got != (Stats{}) {
		t.Errorf("got %+v, want nothing", got)
	}
}
