package health

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func up(context.Context) error   { return nil }
func down(context.Context) error { return errors.New("connection refused") }

func TestReady(t *testing.T) {
	tests := []struct {
		name       string
		checks     map[string]Check
		wantStatus int
	}{
		{"everything is up", map[string]Check{"database": up, "redis": up}, http.StatusOK},
		{"one dependency is down", map[string]Check{"database": up, "redis": down}, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			Ready(tt.checks, slog.New(slog.DiscardHandler))(response, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
			if response.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", response.Code, tt.wantStatus)
			}
		})
	}
}
