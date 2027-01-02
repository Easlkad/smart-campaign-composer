package provider

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"smart-campaign-composer/internal/delivery"
)

var letter = delivery.Letter{ID: "a", Channel: delivery.SMS, To: "1", Text: "Selam"}

func TestAnswersAreExplained(t *testing.T) {
	for status, want := range map[int]delivery.OutcomeKind{
		http.StatusAccepted:            delivery.Delivered,
		http.StatusUnprocessableEntity: delivery.Rejected,
		http.StatusUnauthorized:        delivery.Unauthorized,
		http.StatusForbidden:           delivery.Unauthorized,
		http.StatusTooManyRequests:     delivery.Throttled,
		http.StatusServiceUnavailable:  delivery.Unavailable,
		http.StatusInternalServerError: delivery.NoAnswer,
		http.StatusGatewayTimeout:      delivery.NoAnswer,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(status)
		}))
		got := NewClient(server.URL).Send(t.Context(), letter)
		server.Close()
		if got.Kind != want || got.RetryAfter != 7*time.Second {
			t.Errorf("status %d: got %+v, want kind %d", status, got, want)
		}
	}
}

// An answer must not choose where the data of a customer goes.
func TestARedirectIsNotFollowed(t *testing.T) {
	for _, status := range []int{http.StatusMovedPermanently, http.StatusSeeOther, http.StatusTemporaryRedirect} {
		var followed atomic.Int32
		other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Add(1) }))
		server := httptest.NewServer(http.RedirectHandler(other.URL, status))
		got := NewClient(server.URL).Send(t.Context(), letter)
		server.Close()
		other.Close()
		if followed.Load() != 0 || got.Kind != delivery.Unauthorized {
			t.Errorf("status %d: followed %d times, got kind %d", status, followed.Load(), got.Kind)
		}
	}
}

func TestAProviderThatIsDownHasNotProcessedTheMessage(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	if got := NewClient(server.URL).Send(t.Context(), letter); got.Kind != delivery.Unavailable {
		t.Errorf("got kind %d, want %d", got.Kind, delivery.Unavailable)
	}
}

// The first request opens a connection. The second one reuses it, which is
// when net/http would repeat a request on its own.
func TestABrokenConnectionIsNotRetriedSilently(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) > 1 {
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	client := NewClient(server.URL)

	client.Send(t.Context(), letter)
	if got := client.Send(t.Context(), letter); got.Kind != delivery.NoAnswer {
		t.Errorf("got kind %d, want %d", got.Kind, delivery.NoAnswer)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("the provider saw %d requests, want 2", got)
	}
}

func TestReadRetryAfter(t *testing.T) {
	inOneMinute := time.Now().Add(time.Minute).UTC().Format(http.TimeFormat)
	for header, want := range map[string]time.Duration{
		"": 0, "soon": 0, "-5": 0, "2": 2 * time.Second, "999999999999": maxRetryAfter, inOneMinute: time.Minute,
	} {
		if got := readRetryAfter(header); (got - want).Abs() > 2*time.Second {
			t.Errorf("%q: got %s, want %s", header, got, want)
		}
	}
}
