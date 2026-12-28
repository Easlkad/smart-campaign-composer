package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

// composeTimeout covers a model answer and one correction.
const composeTimeout = 90 * time.Second

type SegmentComposer interface {
	Compose(ctx context.Context, brief string) (compose.SegmentProposal, error)
}

type AudienceCounter interface {
	Count(ctx context.Context, rule segment.Rule) (segment.Audience, error)
}

type segmentHandler struct {
	composer SegmentComposer
	audience AudienceCounter
	logger   *slog.Logger
}

type composeSegmentRequest struct {
	Brief string `json:"brief"`
}

type composeSegmentResponse struct {
	compose.SegmentProposal
	Audience segment.Audience `json:"audience"`
}

type countAudienceRequest struct {
	Rule *segment.Rule `json:"rule"`
}

func (h segmentHandler) compose(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), composeTimeout)
	defer cancel()

	var request composeSegmentRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	proposal, err := h.composer.Compose(ctx, request.Brief)
	if err != nil {
		h.writeError(ctx, w, err)
		return
	}
	audience, err := h.audience.Count(ctx, proposal.Rule)
	if err != nil {
		h.writeError(ctx, w, err)
		return
	}
	writeJSON(w, http.StatusOK, composeSegmentResponse{SegmentProposal: proposal, Audience: audience})
}

// countAudience serves rules that the marketer has edited.
func (h segmentHandler) countAudience(w http.ResponseWriter, r *http.Request) {
	var request countAudienceRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if request.Rule == nil {
		writeInvalidJSON(w, errors.New("rule is required"))
		return
	}
	audience, err := h.audience.Count(r.Context(), *request.Rule)
	if err != nil {
		h.writeError(r.Context(), w, err)
		return
	}
	writeJSON(w, http.StatusOK, audience)
}

func writeInvalidJSON(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_request", Message: err.Error()})
}

func (h segmentHandler) writeError(ctx context.Context, w http.ResponseWriter, err error) {
	status, body := describeError(err)
	if status >= http.StatusInternalServerError {
		h.logger.ErrorContext(ctx, "segment request failed", "code", body.Code, "error", err)
	}
	writeJSON(w, status, body)
}

func describeError(err error) (int, apiError) {
	var invalidRule *validation.Error
	switch {
	case errors.As(err, &invalidRule) && !errors.Is(err, compose.ErrUnusableAnswer):
		return http.StatusUnprocessableEntity, apiError{
			Code: "invalid_rule", Message: "the segment rule is not valid", Details: invalidRule.Problems,
		}
	case errors.Is(err, compose.ErrInvalidBrief):
		return http.StatusUnprocessableEntity, apiError{Code: "invalid_brief", Message: err.Error()}
	case errors.Is(err, compose.ErrRefused):
		return http.StatusUnprocessableEntity, apiError{Code: "brief_refused", Message: compose.ErrRefused.Error()}
	case errors.Is(err, compose.ErrUnusableAnswer):
		return http.StatusBadGateway, apiError{Code: "unusable_answer", Message: compose.ErrUnusableAnswer.Error()}
	case errors.Is(err, compose.ErrModelUnavailable):
		return http.StatusBadGateway, apiError{Code: "llm_unavailable", Message: compose.ErrModelUnavailable.Error()}
	default:
		return http.StatusInternalServerError, apiError{Code: "internal", Message: "something went wrong"}
	}
}
