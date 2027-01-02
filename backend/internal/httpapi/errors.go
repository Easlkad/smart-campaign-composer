package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"smart-campaign-composer/internal/account"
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
	if paused, ok := errors.AsType[*account.TooManyAttemptsError](err); ok {
		w.Header().Set("Retry-After", strconv.Itoa(secondsUntilRetry(paused)))
	}
	logFailure(ctx, logger, status, body, err)
	writeJSON(w, status, body)
}

// logFailure skips mistakes of the client, which are part of normal use.
func logFailure(ctx context.Context, logger *slog.Logger, status int, body apiError, err error) {
	if status >= http.StatusInternalServerError {
		logger.ErrorContext(ctx, "request failed", "code", body.Code, "error", err)
	}
}

func secondsUntilRetry(paused *account.TooManyAttemptsError) int {
	return max(1, int(math.Ceil(paused.RetryIn.Seconds())))
}

// describeAccess returns false for errors that have nothing to do with users.
func describeAccess(err error) (int, apiError, bool) {
	if paused, ok := errors.AsType[*account.TooManyAttemptsError](err); ok {
		return http.StatusTooManyRequests, apiError{
			Code: "too_many_attempts", Message: paused.Error(), Details: map[string]int{"retry_in_seconds": secondsUntilRetry(paused)},
		}, true
	}
	for _, known := range []struct {
		err    error
		status int
		code   string
	}{
		{account.ErrNotSignedIn, http.StatusUnauthorized, "not_signed_in"},
		{account.ErrWrongCredentials, http.StatusUnauthorized, "wrong_credentials"},
		{account.ErrBusy, http.StatusServiceUnavailable, "sign_in_busy"},
		{errNotAllowed, http.StatusForbidden, "not_allowed"},
		{errCrossOrigin, http.StatusForbidden, "cross_origin"},
	} {
		if errors.Is(err, known.err) {
			return known.status, apiError{Code: known.code, Message: known.err.Error()}, true
		}
	}
	return 0, apiError{}, false
}

// describeEditing returns false for errors that have nothing to do with edits by
// instruction.
func describeEditing(err error) (int, apiError, bool) {
	if scope, ok := errors.AsType[*compose.InvalidScopeError](err); ok {
		return http.StatusUnprocessableEntity, apiError{Code: "invalid_scope", Message: scope.Error(), Details: scope.Fields}, true
	}
	if refused, ok := errors.AsType[*compose.InstructionRefusedError](err); ok {
		return http.StatusUnprocessableEntity, apiError{
			Code: "instruction_refused", Message: refused.Error(), Details: []compose.DeclineReason{refused.Reason},
		}, true
	}
	switch {
	case errors.Is(err, compose.ErrAlternativesNeedOneText):
		return http.StatusUnprocessableEntity, apiError{Code: "alternatives_need_one_text", Message: compose.ErrAlternativesNeedOneText.Error()}, true
	case errors.Is(err, campaign.ErrTooManyInstructions):
		return http.StatusUnprocessableEntity, apiError{Code: "too_many_instructions", Message: campaign.ErrTooManyInstructions.Error()}, true
	case errors.Is(err, campaign.ErrProposalNotFound):
		return http.StatusNotFound, apiError{Code: "proposal_not_found", Message: campaign.ErrProposalNotFound.Error()}, true
	default:
		return 0, apiError{}, false
	}
}

func describeError(err error) (int, apiError) {
	if status, body, ok := describeAccess(err); ok {
		return status, body
	}
	if filter, ok := errors.AsType[*invalidFilterError](err); ok {
		return http.StatusBadRequest, apiError{Code: "invalid_filter", Message: filter.Error(), Details: filter.Parameters}
	}
	var invalid *validation.Error
	var missing *campaign.MissingTextsError
	var missingB *campaign.MissingVariantError
	var outdated *campaign.OutdatedTextsError
	var personal *compose.PersonalDataError
	var declined *compose.DeclinedError
	if status, body, ok := describeEditing(err); ok {
		return status, body
	}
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
	case errors.Is(err, compose.ErrNoReaders):
		return http.StatusUnprocessableEntity, apiError{Code: "no_readers", Message: compose.ErrNoReaders.Error()}
	case errors.Is(err, compose.ErrInvalidInstruction):
		return http.StatusUnprocessableEntity, apiError{Code: "invalid_instruction", Message: compose.ErrInvalidInstruction.Error()}
	case errors.Is(err, compose.ErrInvalidLanguages):
		return http.StatusUnprocessableEntity, apiError{Code: "invalid_language", Message: compose.ErrInvalidLanguages.Error()}
	case errors.Is(err, campaign.ErrNotFound):
		return http.StatusNotFound, apiError{Code: "campaign_not_found", Message: campaign.ErrNotFound.Error()}
	case errors.Is(err, campaign.ErrRevisionNotFound):
		return http.StatusNotFound, apiError{Code: "revision_not_found", Message: campaign.ErrRevisionNotFound.Error()}
	case errors.Is(err, campaign.ErrRequestChanged):
		return http.StatusConflict, apiError{Code: "approval_request_changed", Message: campaign.ErrRequestChanged.Error()}
	case errors.Is(err, campaign.ErrVersionConflict):
		return http.StatusConflict, apiError{Code: "version_conflict", Message: campaign.ErrVersionConflict.Error()}
	case errors.Is(err, campaign.ErrAlreadyApproved):
		return http.StatusConflict, apiError{Code: "already_approved", Message: campaign.ErrAlreadyApproved.Error()}
	case errors.Is(err, campaign.ErrApprovalNotRequested):
		return http.StatusConflict, apiError{Code: "approval_not_requested", Message: campaign.ErrApprovalNotRequested.Error()}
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
