package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"smart-campaign-composer/internal/campaign"
)

const (
	progressInterval = time.Second
	// scheduledInterval is enough to notice the start or a cancellation of a
	// campaign that has not begun.
	scheduledInterval = 3 * time.Second
)

type ProgressReader interface {
	Progress(ctx context.Context, id string) (campaign.Progress, error)
}

type progressHandler struct {
	reader ProgressReader
	// stopping is closed when the process ends. Open streams would otherwise
	// hold up the shutdown.
	stopping <-chan struct{}
	logger   *slog.Logger
}

// stream sends the numbers every second until the campaign has finished.
// Before the start of a scheduled campaign there are none, only the news that
// it is still ahead.
// Unchanged numbers are sent too: they keep the connection alive and reveal
// viewers who are gone.
func (h progressHandler) stream(w http.ResponseWriter, r *http.Request) {
	events := eventStream{writer: w}
	for {
		progress, err := h.reader.Progress(r.Context(), r.PathValue("id"))
		if err != nil {
			h.fail(w, r, events.started, err)
			return
		}
		if events.send("progress", progress) != nil || progress.Finished {
			return
		}
		interval := progressInterval
		if !progress.Started && !progress.Stopped {
			interval = scheduledInterval
		}
		select {
		case <-time.After(interval):
		case <-r.Context().Done():
			return
		case <-h.stopping:
			return
		}
	}
}

// fail ends a running stream without a word. The browser then connects again
// and gets the error as a normal response, if it still exists.
func (h progressHandler) fail(w http.ResponseWriter, r *http.Request, started bool, err error) {
	if r.Context().Err() != nil {
		return // The viewer has left.
	}
	if !started {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	h.logger.ErrorContext(r.Context(), "progress stream ended", "error", err)
}
