package campaign

import (
	"time"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/compose"
)

// maxScheduleAhead also covers how old the audience can get: it is chosen at
// the approval, not at the start.
const maxScheduleAhead = 30 * 24 * time.Hour

// Approval is what the marketer has agreed to.
type Approval struct {
	// Version is the one that the marketer has seen.
	Version int `json:"version"`
	// GapsAccepted confirms that the marketer has seen the unsupported parts.
	GapsAccepted bool `json:"gaps_accepted"`
	// EveryoneAccepted confirms that a rule without conditions is meant. The
	// model may have lost the conditions of the brief without noticing.
	EveryoneAccepted bool `json:"everyone_accepted"`
	// GroupsAccepted confirms how a rule with an "or" is read. A model that
	// groups the conditions wrongly does not notice, and no check can tell.
	GroupsAccepted bool `json:"groups_accepted"`
	// FallbacksAccepted lists the languages whose missing text may be replaced
	// by the main one.
	FallbacksAccepted []string `json:"fallbacks_accepted"`
	// ScheduledAt is the time of the first message. Without it, sending
	// begins at once.
	ScheduledAt *time.Time `json:"scheduled_at"`
}

func (a Approval) checkSchedule(now time.Time) error {
	if a.ScheduledAt == nil {
		return nil
	}
	if !a.ScheduledAt.After(now) || a.ScheduledAt.After(now.Add(maxScheduleAhead)) {
		return ErrInvalidSchedule
	}
	return nil
}

// mayBeApprovedBy protects half-finished work of others. Who approves their own
// campaign does not have to ask themselves.
func (c Campaign) mayBeApprovedBy(approver account.User) bool {
	return c.RequestedAt != nil || c.CreatedBy != nil && c.CreatedBy.Username == approver.Username
}

// ConfirmRequest tells whether this version waits for an approval.
func (c Campaign) ConfirmRequest(version int) error {
	switch {
	case c.ApprovedAt != nil:
		return ErrAlreadyApproved
	case c.Declined != "":
		return &compose.DeclinedError{Reason: c.Declined}
	case c.Version != version || c.RequestedAt == nil:
		return ErrVersionConflict
	default:
		return nil
	}
}

// ConfirmApproval tells whether an approved campaign is what this approval
// asked for, so that repeating a request is safe.
func (c Campaign) ConfirmApproval(approval Approval) error {
	switch {
	case c.ApprovedAt == nil && c.Declined != "":
		return &compose.DeclinedError{Reason: c.Declined}
	case c.ApprovedAt == nil || c.Version != approval.Version:
		return ErrVersionConflict
	case !sameTime(c.ScheduledAt, approval.ScheduledAt):
		return ErrOtherSchedule
	default:
		return nil
	}
}

// sameTime ignores what is smaller than a microsecond, which the database
// does not keep.
func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Truncate(time.Microsecond).Equal(b.Truncate(time.Microsecond))
}
