// Package health answers the questions of whatever supervises a process.
package health

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

const readinessTimeout = 2 * time.Second

// Check reports whether a dependency can be reached.
type Check func(ctx context.Context) error

// Live says only that the process can serve requests. It ignores the
// dependencies on purpose: a restart would not bring back the database.
func Live(w http.ResponseWriter, _ *http.Request) {
	respond(w, http.StatusOK, "ok")
}

// Ready says whether the process can do its work, by the names of the
// dependencies that it cannot work without.
func Ready(checks map[string]Check, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()

		for name, check := range checks {
			if err := check(ctx); err != nil {
				logger.WarnContext(ctx, "dependency is not reachable", "dependency", name, "error", err)
				respond(w, http.StatusServiceUnavailable, "unavailable")
				return
			}
		}
		respond(w, http.StatusOK, "ok")
	}
}

func respond(w http.ResponseWriter, code int, status string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": status})
}
