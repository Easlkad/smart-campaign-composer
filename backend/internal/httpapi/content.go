package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

const contentTimeout = 90 * time.Second

type ContentComposer interface {
	Compose(
		ctx context.Context, brief string, rule segment.Rule, onProgress func(compose.ContentProgress) error,
	) (compose.ContentDraft, error)
	Check(ctx context.Context, brief string, rule segment.Rule, edited content.Content) (compose.ContentDraft, error)
}

type contentHandler struct {
	composer ContentComposer
	logger   *slog.Logger
}

type composeContentRequest struct {
	Brief string        `json:"brief"`
	Rule  *segment.Rule `json:"rule"`
}

type checkContentRequest struct {
	Brief   string           `json:"brief"`
	Rule    *segment.Rule    `json:"rule"`
	Content *content.Content `json:"content"`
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

// check serves texts that the marketer is editing. A text with problems is a
// normal answer here, not an error.
func (h contentHandler) check(w http.ResponseWriter, r *http.Request) {
	var request checkContentRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if request.Rule == nil || request.Content == nil {
		writeInvalidJSON(w, errors.New("rule and content are required"))
		return
	}
	draft, err := h.composer.Check(r.Context(), request.Brief, *request.Rule, *request.Content)
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, draft)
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
