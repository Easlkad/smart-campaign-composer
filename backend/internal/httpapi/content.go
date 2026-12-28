package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/segment"
)

const contentTimeout = 90 * time.Second

type ContentComposer interface {
	Compose(
		ctx context.Context, brief string, rule segment.Rule, onProgress func(compose.ContentProgress) error,
	) (compose.ContentDraft, error)
}

type contentHandler struct {
	composer ContentComposer
	logger   *slog.Logger
}

type composeContentRequest struct {
	Brief string        `json:"brief"`
	Rule  *segment.Rule `json:"rule"`
}

// compose streams any number of "progress" events, followed by one "draft"
// or "error" event. The draft replaces everything that was streamed.
func (h contentHandler) compose(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), contentTimeout)
	defer cancel()

	var request composeContentRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if request.Rule == nil {
		writeInvalidJSON(w, errors.New("rule is required"))
		return
	}

	stream := &eventStream{writer: w}
	draft, err := h.composer.Compose(ctx, request.Brief, *request.Rule, func(progress compose.ContentProgress) error {
		return stream.send("progress", progress)
	})
	if err == nil {
		err = stream.send("draft", draft)
	}
	if err == nil || r.Context().Err() != nil {
		return // Finished, or the marketer has closed the page.
	}
	h.reportError(ctx, stream, err)
}

func (h contentHandler) reportError(ctx context.Context, stream *eventStream, err error) {
	if !stream.started {
		writeError(ctx, stream.writer, h.logger, err)
		return
	}
	status, body := describeError(err)
	logFailure(ctx, h.logger, status, body, err)
	// A failed write means that nobody is listening anymore.
	_ = stream.send("error", body)
}
