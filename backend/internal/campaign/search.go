package campaign

import "time"

// State is what people call the situation of a campaign. Every campaign is in
// exactly one state.
type State string

const (
	StateDraft     State = "draft"
	StateRequested State = "requested"
	StateDeclined  State = "declined"
	// StateScheduled is approved, with the start still ahead.
	StateScheduled State = "scheduled"
	// StateCancelled was stopped before the start.
	StateCancelled State = "cancelled"
	StateSending   State = "sending"
	StateFinished  State = "finished"
	// StateStopping was stopped, and still has messages that are being closed.
	StateStopping State = "stopping"
	StateStopped  State = "stopped"
)

var States = []State{
	StateDraft, StateRequested, StateDeclined, StateScheduled, StateCancelled, StateSending, StateFinished, StateStopping, StateStopped,
}

// Search selects campaigns. An empty field does not restrict anything.
type Search struct {
	// Text is a part of the brief. Letter case does not matter.
	Text   string
	States []State
	// CreatedBy is a username.
	CreatedBy string
	// CreatedFrom is included, CreatedBefore is not.
	CreatedFrom, CreatedBefore time.Time
	OldestFirst                bool
	// Cursor is nil for the first page.
	Cursor *Cursor
}

// Cursor is a place between two campaigns. It stays valid when the campaign
// that it names does not match the search anymore.
type Cursor struct {
	CampaignID string
	// Backwards leads to the page before the campaign, not after it.
	Backwards bool
}

type Page struct {
	Campaigns []Summary
	Total     int
	// TotalIsMinimum means that there are more than Total, which is not
	// counted to the end.
	TotalIsMinimum bool
	// Previous and Next are nil when there is nothing in that direction.
	Previous, Next *Cursor
}
