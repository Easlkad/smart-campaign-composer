// Package httpapi exposes the application over HTTP.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// NewRouter wires every endpoint of the api process.
func NewRouter(database Pinger, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)
	mux.HandleFunc("GET /health/ready", handleReady(database, logger))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status line is already sent, so a failed write cannot be reported to the client.
	_ = json.NewEncoder(w).Encode(body)
}
