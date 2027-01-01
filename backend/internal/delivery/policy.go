package delivery

import (
	"math/rand/v2"
	"time"
)

// OutcomeKind is what the provider's answer means for the message.
type OutcomeKind int

const (
	// NoAnswer means the message may or may not have been delivered. It is
	// the zero value, because it is the careful assumption.
	NoAnswer OutcomeKind = iota
	Delivered
	// Rejected is final: the provider will never accept this message.
	Rejected
	// Throttled and Unavailable messages were certainly not processed.
	Throttled
	Unavailable
	// Unauthorized means that the provider refuses us, not the message: a key
	// is wrong or was withdrawn. Nothing was processed.
	Unauthorized
)

func (k OutcomeKind) String() string {
	switch k {
	case Delivered:
		return "delivered"
	case Rejected:
		return "rejected"
	case Throttled:
		return "throttled"
	case Unavailable:
		return "unavailable"
	case Unauthorized:
		return "unauthorized"
	default:
		return "no_answer"
	}
}

type Outcome struct {
	Kind OutcomeKind
	// RetryAfter is the pause that the provider asked for, or zero.
	RetryAfter time.Duration
}

// healthy tells whether the provider did its job, whatever it decided.
func (o Outcome) healthy() bool {
	return o.Kind == Delivered || o.Kind == Rejected
}

type Status string

const (
	Pending Status = "pending"
	Sent    Status = "sent"
	Failed  Status = "failed"
	Unknown Status = "unknown"
	// Skipped is set by the queue, when a customer may not be contacted or the
	// campaign was stopped.
	Skipped Status = "skipped"
)

// Reasons that are stored with a message.
const (
	ReasonThrottled       = "throttled"
	ReasonUnavailable     = "unavailable"
	ReasonUnauthorized    = "unauthorized"
	ReasonNoAnswer        = "no_answer"
	ReasonRejected        = "rejected"
	ReasonUnfitContent    = "unfit_content"
	ReasonUntrustedLink   = "untrusted_link"
	ReasonTooManyAttempts = "too_many_attempts"
	ReasonRetriedTooLong  = "retried_too_long"
	ReasonNoConsent       = "no_consent"
	ReasonLeftSegment     = "left_segment"
	ReasonCustomerDeleted = "customer_deleted"
	ReasonWorkerLost      = "worker_lost"
	// ReasonDelayed belongs to a message that has not left the worker.
	ReasonDelayed         = "delayed"
	ReasonCampaignStopped = "campaign_stopped"
	// ReasonNotPrepared belongs to recipients who have no message at all.
	ReasonNotPrepared = "not_prepared"
)

// DoubtfulReasons mean that an attempt may have delivered the message.
var DoubtfulReasons = []string{ReasonNoAnswer, ReasonWorkerLost}

// Result is what happens to the message next.
type Result struct {
	Status Status
	Reason string
	// UsedAttempt is true when the failure costs the message a chance.
	UsedAttempt bool
	// RetryIn is set for a pending message.
	RetryIn time.Duration
}

const (
	maxAttempts  = 5
	maxRetryTime = time.Hour
	// maxRepairTime leaves a night for people to replace a key. It still ends,
	// because some providers may answer the same way about a single recipient.
	maxRepairTime = 24 * time.Hour
	firstRetry    = time.Second
	longestRetry  = time.Minute
	// retryJitter spreads retries by 20% in both directions, so messages
	// that failed together do not come back together.
	retryJitter = 0.2
)

// decide turns an outcome into the next step. The provider's idempotency
// decides whether a message without an answer may be sent again.
func decide(message Message, outcome Outcome, idempotent bool) Result {
	switch outcome.Kind {
	case Delivered:
		return Result{Status: Sent}
	case Rejected:
		return Result{Status: Failed, Reason: ReasonRejected}
	case Throttled:
		// The speed was wrong, not the message, so it keeps its chances.
		return retry(message, outcome, Result{Reason: ReasonThrottled}, maxRetryTime)
	case Unavailable:
		return retry(message, outcome, Result{Reason: ReasonUnavailable, UsedAttempt: true}, maxRetryTime)
	case Unauthorized:
		return retry(message, outcome, Result{Reason: ReasonUnauthorized}, maxRepairTime)
	default:
		if !idempotent {
			return Result{Status: Unknown, Reason: ReasonNoAnswer}
		}
		return retry(message, outcome, Result{Reason: ReasonNoAnswer, UsedAttempt: true}, maxRetryTime)
	}
}

func retry(message Message, outcome Outcome, result Result, maxTime time.Duration) Result {
	if result.UsedAttempt && message.Attempts+1 >= maxAttempts {
		return Result{Status: Failed, Reason: ReasonTooManyAttempts, UsedAttempt: true}
	}
	if message.RetryingFor >= maxTime {
		return Result{Status: Failed, Reason: ReasonRetriedTooLong, UsedAttempt: result.UsedAttempt}
	}
	result.Status = Pending
	result.RetryIn = max(RetryPause(message.Claims), outcome.RetryAfter)
	return result
}

// RetryPause is the time to wait after the given number of attempts.
func RetryPause(attempts int) time.Duration { return withJitter(backoff(attempts)) }

// backoff doubles the pause with every attempt: 1s, 2s, 4s and so on.
func backoff(attempts int) time.Duration {
	pause := firstRetry
	for range attempts - 1 {
		pause *= 2
		if pause >= longestRetry {
			return longestRetry
		}
	}
	return pause
}

func withJitter(pause time.Duration) time.Duration {
	factor := 1 - retryJitter + 2*retryJitter*rand.Float64()
	return time.Duration(float64(pause) * factor)
}
