package campaign

import "time"

// Summary is one line in the list of campaigns.
type Summary struct {
	ID string `json:"id"`
	// Brief is only the beginning of a long brief.
	Brief      string     `json:"brief"`
	CreatedAt  time.Time  `json:"created_at"`
	ApprovedAt *time.Time `json:"approved_at"`
	StoppedAt  *time.Time `json:"stopped_at"`
	// The numbers cover all channels and stay zero until the approval.
	Messages int `json:"messages"`
	Waiting  int `json:"waiting"`
	Sent     int `json:"sent"`
}
