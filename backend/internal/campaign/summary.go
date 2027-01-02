package campaign

import (
	"time"

	"smart-campaign-composer/internal/compose"
)

// Summary is one line in the list of campaigns.
type Summary struct {
	ID    string `json:"id"`
	State State  `json:"state"`
	// Brief is only the beginning of a long brief.
	Brief      string     `json:"brief"`
	CreatedAt  time.Time  `json:"created_at"`
	ApprovedAt *time.Time `json:"approved_at"`
	// ScheduledAt is nil when sending began right after the approval.
	ScheduledAt *time.Time `json:"scheduled_at"`
	StoppedAt   *time.Time `json:"stopped_at"`
	// Declined is why the campaign can never be approved, empty otherwise.
	Declined compose.DeclineReason `json:"declined"`
	// Started is false as long as the start is ahead, and stays false when
	// the campaign was stopped before it.
	Started bool `json:"started"`
	// The numbers cover all channels and stay zero until the approval.
	Messages int `json:"messages"`
	Waiting  int `json:"waiting"`
	Sent     int `json:"sent"`
	// CreatedBy is nil for campaigns from before there were users.
	CreatedBy *Person `json:"created_by"`
	ApprovalRequest
}
