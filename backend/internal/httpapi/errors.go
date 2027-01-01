package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"smart-campaign-composer/internal/campaign"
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
	var invalid *validation.Error
	var missing *campaign.MissingTextsError
	var missingB *campaign.MissingVariantError
	var outdated *campaign.OutdatedTextsError
	var personal *compose.PersonalDataError
	var declined *compose.DeclinedError
	hasProblems := errors.As(err, &invalid)
	switch {
	case hasProblems && errors.Is(err, campaign.ErrInvalidContent):
		return http.StatusUnprocessableEntity, apiError{
			Code: "invalid_content", Message: campaign.ErrInvalidContent.Error(), Details: invalid.Problems,
		}
	case errors.As(err, &missing):
		return http.StatusUnprocessableEntity, apiError{Code: "missing_texts", Message: missing.Error(), Details: missing.Languages}
	case errors.As(err, &missingB):
		return http.StatusUnprocessableEntity, apiError{Code: "missing_variant", Message: missingB.Error(), Details: missingB.Languages}
	case errors.As(err, &outdated):
		return http.StatusUnprocessableEntity, apiError{Code: "outdated_texts", Message: outdated.Error(), Details: outdated.Texts}
	case errors.Is(err, compose.ErrInvalidAngle):
		return http.StatusUnprocessableEntity, apiError{Code: "invalid_angle", Message: compose.ErrInvalidAngle.Error()}
	case errors.Is(err, compose.ErrInvalidLanguage) && !errors.Is(err, compose.ErrUnusableAnswer):
		return http.StatusUnprocessableEntity, apiError{Code: "invalid_language", Message: compose.ErrInvalidLanguage.Error()}
	case errors.Is(err, campaign.ErrNotFound):
		return http.StatusNotFound, apiError{Code: "campaign_not_found", Message: campaign.ErrNotFound.Error()}
	case errors.Is(err, campaign.ErrVersionConflict):
		return http.StatusConflict, apiError{Code: "version_conflict", Message: campaign.ErrVersionConflict.Error()}
	case errors.Is(err, campaign.ErrAlreadyApproved):
		return http.StatusConflict, apiError{Code: "already_approved", Message: campaign.ErrAlreadyApproved.Error()}
	case errors.Is(err, campaign.ErrOtherSchedule):
		return http.StatusConflict, apiError{Code: "other_schedule", Message: campaign.ErrOtherSchedule.Error()}
	case errors.Is(err, campaign.ErrInvalidSchedule):
		return http.StatusUnprocessableEntity, apiError{Code: "invalid_schedule", Message: campaign.ErrInvalidSchedule.Error()}
	case errors.Is(err, campaign.ErrNotApproved):
		return http.StatusConflict, apiError{Code: "not_approved", Message: campaign.ErrNotApproved.Error()}
	case errors.Is(err, campaign.ErrGapsNotAccepted):
		return http.StatusUnprocessableEntity, apiError{Code: "gaps_not_accepted", Message: campaign.ErrGapsNotAccepted.Error()}
	case errors.Is(err, campaign.ErrEveryoneNotAccepted):
		return http.StatusUnprocessableEntity, apiError{Code: "everyone_not_accepted", Message: campaign.ErrEveryoneNotAccepted.Error()}
	case errors.Is(err, campaign.ErrGroupsNotAccepted):
		return http.StatusUnprocessableEntity, apiError{Code: "groups_not_accepted", Message: campaign.ErrGroupsNotAccepted.Error()}
	case errors.Is(err, campaign.ErrUnclearSegment):
		return http.StatusUnprocessableEntity, apiError{Code: "unclear_segment", Message: campaign.ErrUnclearSegment.Error()}
	case errors.Is(err, campaign.ErrNoRecipients):
		return http.StatusUnprocessableEntity, apiError{Code: "no_recipients", Message: campaign.ErrNoRecipients.Error()}
	case hasProblems && !errors.Is(err, compose.ErrUnusableAnswer):
		return http.StatusUnprocessableEntity, apiError{
			Code: "invalid_rule", Message: "the segment rule is not valid", Details: invalid.Problems,
		}
	case errors.Is(err, compose.ErrInvalidBrief):
		return http.StatusUnprocessableEntity, apiError{Code: "invalid_brief", Message: err.Error()}
	case errors.As(err, &personal) && personal.InOriginal:
		return http.StatusUnprocessableEntity, apiError{Code: "personal_data_in_text", Message: personal.Error(), Details: personal.Kinds}
	case errors.As(err, &personal):
		return http.StatusUnprocessableEntity, apiError{Code: "personal_data", Message: personal.Error(), Details: personal.Kinds}
	case errors.As(err, &declined):
		return http.StatusUnprocessableEntity, apiError{
			Code: "brief_refused", Message: compose.ErrRefused.Error(), Details: []compose.DeclineReason{declined.Reason},
		}
	case errors.Is(err, compose.ErrRefused):
		return http.StatusUnprocessableEntity, apiError{Code: "brief_refused", Message: compose.ErrRefused.Error()}
	case errors.Is(err, compose.ErrUnusableAnswer):
		return http.StatusBadGateway, apiError{Code: "unusable_answer", Message: compose.ErrUnusableAnswer.Error()}
	case errors.Is(err, compose.ErrModelLimit):
		return http.StatusTooManyRequests, apiError{Code: "llm_limit_reached", Message: compose.ErrModelLimit.Error()}
	case errors.Is(err, compose.ErrModelUnavailable):
		return http.StatusBadGateway, apiError{Code: "llm_unavailable", Message: compose.ErrModelUnavailable.Error()}
	default:
		return http.StatusInternalServerError, apiError{Code: "internal", Message: "something went wrong"}
	}
}
