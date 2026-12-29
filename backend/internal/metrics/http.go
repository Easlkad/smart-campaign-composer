package metrics

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var httpBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 90}

// MeasureHTTP counts the requests by route. The handler must be a ServeMux,
// because only that one notes the route on the request.
func MeasureHTTP(registry prometheus.Registerer, mux http.Handler) http.Handler {
	requests := newCounter(registry, "http_requests_total", "Answered requests.", "route", "status")
	duration := newHistogram(registry, "http_request_duration_seconds",
		"Time until a request was answered, without event streams.", httpBuckets, "route")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		mux.ServeHTTP(recorder, r)

		// A path that matches no route is not used as a label: anybody could
		// create an endless number of them.
		route := r.Pattern
		if route == "" {
			route = "none"
		}
		requests.WithLabelValues(route, strconv.Itoa(recorder.status)).Inc()
		// A stream lasts as long as somebody watches, which says nothing
		// about the speed of the application.
		if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") {
			duration.WithLabelValues(route).Observe(time.Since(startedAt).Seconds())
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach Flush, which event streams need.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
