// Package campaign keeps campaigns from the first draft to the approval.
package campaign

import (
	"errors"
	"time"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

var (
	ErrNotFound        = errors.New("the campaign does not exist")
	ErrVersionConflict = errors.New("the campaign has changed since it was read")
	ErrAlreadyApproved = errors.New("the campaign is already approved")
	ErrInvalidContent  = errors.New("the content has problems")
	ErrNoRecipients    = errors.New("nobody in the segment may be contacted")
)

// Draft is the part of a campaign that can change until the approval.
type Draft struct {
	Rule    segment.Rule    `json:"rule"`
	Content content.Content `json:"content"`
}

type Campaign struct {
	ID    string `json:"id"`
	Brief string `json:"brief"`
	Draft
	// Version grows with every edit.
	Version    int        `json:"version"`
	CreatedAt  time.Time  `json:"created_at"`
	ApprovedAt *time.Time `json:"approved_at"`
	// Messages stays empty until the approval.
	Messages MessageCount `json:"messages"`
}

// MessageCount is the number of messages that were queued on each channel.
type MessageCount struct {
	SMS   int `json:"sms"`
	Email int `json:"email"`
}
