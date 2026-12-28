package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/validation"
)

// apiError is the body of every failed request. The code is for the web
// application, the message is for people.
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func writeInvalidJSON(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, apiError{Code: "invalid_request", Message: err.Error()})
}

func writeError(ctx context.Context, w http.ResponseWriter, logger *slog.Logger, err error) {
	status, body := describeError(err)
	logFailure(ctx, logger, status, body, err)
	writeJSON(w, status, body)
}

// logFailure skips mistakes of the client, which are part of normal use.
func logFailure(ctx context.Context, logger *slog.Logger, status int, body apiError, err error) {
	if status >= http.StatusInternalServerError {
		logger.ErrorContext(ctx, "request failed", "code", body.Code, "error", err)
	}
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
