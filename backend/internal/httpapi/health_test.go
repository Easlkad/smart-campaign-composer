package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeDatabase struct{ err error }

func (f fakeDatabase) Ping(context.Context) error { return f.err }

func TestHealthEndpoints(t *testing.T) {
	databaseUp := fakeDatabase{}
	databaseDown := fakeDatabase{err: errors.New("connection refused")}

	tests := []struct {
		name       string
		path       string
		database   Pinger
		wantStatus int
	}{
		{"live when database is up", "/health/live", databaseUp, http.StatusOK},
		{"live when database is down", "/health/live", databaseDown, http.StatusOK},
		{"ready when database is up", "/health/ready", databaseUp, http.StatusOK},
		{"not ready when database is down", "/health/ready", databaseDown, http.StatusServiceUnavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := NewRouter(Dependencies{Database: tt.database, Logger: slog.New(slog.DiscardHandler)})
			response := httptest.NewRecorder()

			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if response.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", response.Code, tt.wantStatus)
			}
		})
	}
}
