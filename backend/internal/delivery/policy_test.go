package delivery

import (
	"testing"
	"time"
)

func TestDecide(t *testing.T) {
	fresh := Message{Claims: 1}
	lastChance := Message{Claims: 5, Attempts: 4}
	old := Message{Claims: 9, RetryingFor: 2 * time.Hour}

	tests := []struct {
		name       string
		message    Message
		outcome    OutcomeKind
		idempotent bool
		want       Result
	}{
		{"delivered", fresh, Delivered, true, Result{Status: Sent}},
		{"rejected", fresh, Rejected, true, Result{Status: Failed, Reason: ReasonRejected}},
		{"throttled", fresh, Throttled, true, Result{Status: Pending, Reason: ReasonThrottled}},
		{"throttling costs no chance", lastChance, Throttled, true, Result{Status: Pending, Reason: ReasonThrottled}},
		{"throttled for too long", old, Throttled, true, Result{Status: Failed, Reason: ReasonRetriedTooLong}},
		{"a wrong key does not harm the message", old, Unauthorized, false, Result{Status: Pending, Reason: ReasonUnauthorized}},
		{"a wrong key for too long", Message{Claims: 99, RetryingFor: 25 * time.Hour}, Unauthorized, true, Result{Status: Failed, Reason: ReasonRetriedTooLong}},
		{"unavailable", fresh, Unavailable, false, Result{Status: Pending, Reason: ReasonUnavailable, UsedAttempt: true}},
		{"unavailable at the last chance", lastChance, Unavailable, true, Result{Status: Failed, Reason: ReasonTooManyAttempts, UsedAttempt: true}},
		{"no answer, safe to repeat", fresh, NoAnswer, true, Result{Status: Pending, Reason: ReasonNoAnswer, UsedAttempt: true}},
		{"no answer, not safe to repeat", fresh, NoAnswer, false, Result{Status: Unknown, Reason: ReasonNoAnswer}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decide(tt.message, Outcome{Kind: tt.outcome}, tt.idempotent)
			if (got.RetryIn > 0) != (got.Status == Pending) {
				t.Errorf("got status %s with a pause of %s", got.Status, got.RetryIn)
			}
			got.RetryIn = 0
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestBackoffDoublesUpToALimit(t *testing.T) {
	for claims, want := range map[int]time.Duration{
		1: time.Second, 2: 2 * time.Second, 4: 8 * time.Second, 7: time.Minute, 1000: time.Minute,
	} {
		if got := backoff(claims); got != want {
			t.Errorf("claim %d: got %s, want %s", claims, got, want)
		}
	}
}

func TestTheProvidersPauseIsRespected(t *testing.T) {
	got := decide(Message{Claims: 1}, Outcome{Kind: Throttled, RetryAfter: 30 * time.Second}, true)
	if got.RetryIn != 30*time.Second {
		t.Errorf("got a pause of %s, want 30s", got.RetryIn)
	}
}
