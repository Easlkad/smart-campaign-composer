package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/campaign"
)

// fakeProgress finishes, or fails, with the given call.
type fakeProgress struct {
	calls, finishAt int
	// startAt is the call from which on a scheduled campaign has started.
	startAt int
	err     error
}

func (p *fakeProgress) Progress(context.Context, string) (campaign.Progress, error) {
	p.calls++
	if p.calls >= p.finishAt && p.err != nil {
		return campaign.Progress{}, p.err
	}
	progress := campaign.Progress{Started: p.calls >= p.startAt, Finished: p.calls >= p.finishAt}
	if progress.Finished {
		at := time.Date(2027, 1, 3, 7, 20, 0, 0, time.UTC)
		progress.Stopped, progress.StoppedAt, progress.StoppedBy, progress.FinishedAt = true, &at, &campaign.Person{Username: "ada", Name: "Ada"}, &at
	}
	return progress, nil
}

func streamProgress(ctx context.Context, reader ProgressReader, stopping <-chan struct{}) *httptest.ResponseRecorder {
	router := signedInRouter(Dependencies{Metrics: prometheus.NewRegistry(), Progress: reader, Stopping: stopping, Logger: slog.New(slog.DiscardHandler)})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodGet, "/campaigns/a/progress", nil))
	return recorder
}

func countEvents(recorder *httptest.ResponseRecorder) int {
	return strings.Count(recorder.Body.String(), "event: progress\n")
}

func TestProgressIsStreamedUntilTheEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		startedAt := time.Now()
		recorder := streamProgress(t.Context(), &fakeProgress{finishAt: 3}, nil)

		if got := countEvents(recorder); got != 3 {
			t.Errorf("got %d events, want 3", got)
		}
		if passed := time.Since(startedAt); passed != 2*time.Second {
			t.Errorf("took %s, want one event per second", passed)
		}
		events := strings.Split(strings.TrimSpace(recorder.Body.String()), "\n\n")
		const running = `"finished":false,"stopped":false,"stopped_at":null,"stopped_by":null,"finished_at":null}`
		const ended = `"finished":true,"stopped":true,"stopped_at":"2027-01-03T07:20:00Z","stopped_by":{"username":"ada","name":"Ada"},"finished_at":"2027-01-03T07:20:00Z"}`
		if !strings.HasSuffix(events[0], running) || !strings.HasSuffix(events[len(events)-1], ended) {
			t.Errorf("got the events %q", events)
		}
	})
}

func TestAScheduledCampaignIsWatchedSlowlyUntilItStarts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		startedAt := time.Now()
		recorder := streamProgress(t.Context(), &fakeProgress{startAt: 3, finishAt: 5}, nil)

		// Two long pauses before the start and two short ones after it.
		if passed := time.Since(startedAt); countEvents(recorder) != 5 || passed != 2*scheduledInterval+2*time.Second {
			t.Errorf("got %d events in %s", countEvents(recorder), passed)
		}
	})
}

func TestProgressStreamEndsEarly(t *testing.T) {
	const endless = 1000
	t.Run("when the viewer leaves", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
			defer cancel()
			if got := countEvents(streamProgress(ctx, &fakeProgress{finishAt: endless}, nil)); got != 2 {
				t.Errorf("got %d events, want 2", got)
			}
		})
	})
	t.Run("when the process stops", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			stopping := make(chan struct{})
			close(stopping)
			if got := countEvents(streamProgress(t.Context(), &fakeProgress{finishAt: endless}, stopping)); got != 1 {
				t.Errorf("got %d events, want 1", got)
			}
		})
	})
	t.Run("when counting fails", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			recorder := streamProgress(t.Context(), &fakeProgress{finishAt: 2, err: errors.New("no database")}, nil)
			if recorder.Code != http.StatusOK || countEvents(recorder) != 1 || strings.Contains(recorder.Body.String(), "internal") {
				t.Errorf("got status %d and body %q", recorder.Code, recorder.Body)
			}
		})
	})
}

func TestProgressOfADraft(t *testing.T) {
	recorder := streamProgress(t.Context(), &fakeProgress{err: campaign.ErrNotApproved}, nil)
	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), `"not_approved"`) {
		t.Errorf("got status %d and body %s", recorder.Code, recorder.Body)
	}
}
