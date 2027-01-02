// Package campaign keeps campaigns from the first draft to the approval.
package campaign

import (
	"errors"
	"time"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

var (
	ErrNotFound             = errors.New("the campaign does not exist")
	ErrVersionConflict      = errors.New("the campaign has changed since it was read")
	ErrRequestChanged       = errors.New("somebody has asked for the approval since the campaign was read")
	ErrAlreadyApproved      = errors.New("the campaign is already approved")
	ErrInvalidContent       = errors.New("the content has problems")
	ErrNoRecipients         = errors.New("nobody in the segment may be contacted")
	ErrGapsNotAccepted      = errors.New("parts of the brief are not covered, which must be accepted first")
	ErrEveryoneNotAccepted  = errors.New("the rule selects every customer, which must be accepted first")
	ErrGroupsNotAccepted    = errors.New("the rule contains an \"or\", whose reading must be accepted first")
	ErrInvalidSchedule      = errors.New("the start must be in the future and at most 30 days away")
	ErrOtherSchedule        = errors.New("the campaign is already approved for another time")
	ErrApprovalNotRequested = errors.New("nobody has asked to approve this version of the campaign")
	ErrUnclearSegment       = errors.New("the brief was not understood, so the rule selects everyone by accident")
)

// Draft is the part of a campaign that can change until the approval.
type Draft struct {
	Rule segment.Rule `json:"rule"`
	// Texts has at most one text for each language and variant, those in the
	// main language first.
	Texts []Text `json:"texts"`
	// AngleB starts an A/B test. It is the angle of text B in every language,
	// and empty without a test.
	AngleB content.Angle `json:"angle_b"`
	// Languages are the ones to write to customers in, the main one first. Who
	// speaks another one gets the main language.
	Languages []string `json:"languages"`
	// Instructions are wishes that later texts have to follow too, the oldest
	// first.
	Instructions []compose.Instruction `json:"instructions"`
}

// Origin is where a campaign came from.
type Origin struct {
	Brief string `json:"brief"`
	// Language is the one of the brief. Customers get it when there is no
	// text in their own language.
	Language string `json:"language"`
	// Unsupported lists the parts of the brief that the first rule could not
	// express. Editing the rule changes only what is said about them.
	Unsupported []segment.Gap `json:"unsupported"`
}

// Person is a user as others see them.
type Person struct {
	Username string `json:"username"`
	Name     string `json:"name"`
}

// ApprovalRequest says that somebody wants a campaign to be approved as it is.
// Both are nil without a request, and again after an edit.
type ApprovalRequest struct {
	RequestedAt *time.Time `json:"approval_requested_at"`
	RequestedBy *Person    `json:"approval_requested_by"`
}

type Campaign struct {
	ID string `json:"id"`
	Origin
	Draft
	// Version grows with every edit.
	Version    int        `json:"version"`
	CreatedAt  time.Time  `json:"created_at"`
	ApprovedAt *time.Time `json:"approved_at"`
	// ScheduledAt is the time of the first message, or nil when sending
	// begins right after the approval.
	ScheduledAt *time.Time `json:"scheduled_at"`
	// StoppedAt is set when the marketer has stopped the approved campaign.
	StoppedAt *time.Time `json:"stopped_at"`
	// SendingStartedAt is when the campaign was due, by the approval or the
	// schedule. Its first message may have waited for other campaigns.
	SendingStartedAt *time.Time `json:"sending_started_at"`
	// SendingFinishedAt is when the last message was closed. It is nil until a
	// worker has noticed that, and when sending never started.
	SendingFinishedAt *time.Time `json:"sending_finished_at"`
	// Declined is set for good when the model has refused one of the texts.
	// The brief is the same in every language, so nothing of it may be sent.
	Declined compose.DeclineReason `json:"declined"`
	// GapsAccepted is true when the approval has accepted the unsupported parts.
	GapsAccepted bool `json:"gaps_accepted"`
	// FallbacksAccepted lists languages whose text was missing at the approval.
	FallbacksAccepted []string `json:"fallbacks_accepted"`
	// Messages stays empty until the approval.
	Messages MessageCount `json:"messages"`
	// The people are nil for what has not happened, or happened before there
	// were users.
	CreatedBy  *Person `json:"created_by"`
	ApprovedBy *Person `json:"approved_by"`
	StoppedBy  *Person `json:"stopped_by"`
	ApprovalRequest
}

// VariantCounts shows how an A/B test divides the customers.
type VariantCounts struct {
	A VariantCount `json:"a"`
	B VariantCount `json:"b"`
}

type VariantCount struct {
	// People counts a customer once, also when both channels reach them.
	People int `json:"people"`
	SMS    int `json:"sms"`
	Email  int `json:"email"`
}

// MessageCount is the number of messages that were queued on each channel.
type MessageCount struct {
	SMS   int `json:"sms"`
	Email int `json:"email"`
}
