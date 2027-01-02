package campaign

import (
	"cmp"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"time"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

var ErrRevisionNotFound = errors.New("this version of the campaign does not exist or was not kept")

// EventKind is what happened to a campaign.
type EventKind string

const (
	EventCreated  EventKind = "created"
	EventEdited   EventKind = "edited"
	EventRestored EventKind = "restored"
	// EventInstructed is an accepted proposal.
	EventInstructed        EventKind = "instructed"
	EventApprovalRequested EventKind = "approval_requested"
	// EventRequestEnded comes before the edit that has ended the request.
	EventRequestEnded EventKind = "request_ended"
	EventApproved     EventKind = "approved"
	// EventScheduled follows the approval of a campaign that starts later.
	EventScheduled EventKind = "scheduled"
	// EventCancelled is a stop before the start.
	EventCancelled EventKind = "cancelled"
	EventStopped   EventKind = "stopped"
	EventDeclined  EventKind = "declined"
	// EventTrackingStarted is for campaigns that are older than the history.
	EventTrackingStarted EventKind = "tracking_started"
)

// Snapshot is everything that an edit can change.
type Snapshot struct {
	Draft
	Unsupported []segment.Gap `json:"unsupported"`
}

func (c Campaign) Snapshot() Snapshot { return Snapshot{Draft: c.Draft, Unsupported: c.Unsupported} }

// Revision is a version of the draft as it was saved.
type Revision struct {
	Version int       `json:"version"`
	At      time.Time `json:"at"`
	By      *Person   `json:"by"`
	Snapshot
}

// Edit replaces a draft that the caller has read.
type Edit struct {
	// Before is the campaign as it was read.
	Before Campaign
	After  Snapshot
	// RestoredFrom is the version that the draft was taken from, or 0.
	RestoredFrom int
	// Instructed is nil unless the draft is an accepted proposal.
	Instructed *Instructed
	// KnownRequest is the only request for approval that the edit may end.
	KnownRequest KnownRequest
}

// KnownRequest is the request for approval that a person has seen. A new one
// does not change the version of the campaign.
type KnownRequest struct {
	// At is nil when there was none, or when the caller does not say.
	At *time.Time
}

// Restoration makes an old version the draft again.
type Restoration struct {
	// Version and Request are what the person has seen.
	Version int
	Request KnownRequest
	// From is the version to return to.
	From int
}

// HistoryRequest selects one page of events.
type HistoryRequest struct {
	// EverySave shows edits one by one that are otherwise a single line.
	EverySave bool
	// Before is the number of an event. The page begins with the one before
	// it. 0 means the newest.
	Before int
}

// Event is one line of the history, which may stand for several edits.
type Event struct {
	// Number is the place within the campaign, of the last edit in a group.
	Number int `json:"number"`
	// GroupStart is the number of the first edit in the group, or of the event
	// itself. It stays the same while the group grows.
	GroupStart int       `json:"group_start"`
	Kind       EventKind `json:"kind"`
	Version    int       `json:"version"`
	// PreviousVersion is nil when the event has made no version, or when the
	// one before was not kept.
	PreviousVersion *int      `json:"previous_version"`
	Saves           int       `json:"saves"`
	BeganAt         time.Time `json:"began_at"`
	At              time.Time `json:"at"`
	By              *Person   `json:"by"`
	// Changes is nil when there is nothing to compare.
	Changes *Changes        `json:"changes"`
	Details json.RawMessage `json:"details"`
}

type History struct {
	Events []Event
	// Before asks for the next page, and is 0 on the last one.
	Before int
}

// Changes tells what is different between two versions.
type Changes struct {
	Rule   bool `json:"rule"`
	AngleB bool `json:"angle_b"`
	// Languages is about the choice, not about the texts.
	Languages    bool         `json:"languages"`
	Instructions bool         `json:"instructions"`
	Texts        []TextChange `json:"texts"`
}

type TextChange struct {
	Language string          `json:"language"`
	Variant  content.Variant `json:"variant"`
	// Change is "added", "removed", "edited", or "checked" when only the
	// judgement about the text is different.
	Change string `json:"change"`
}

// Compare lists the texts by language and variant.
func Compare(before, after Snapshot) Changes {
	changes := Changes{
		Rule: !before.Rule.Equal(after.Rule), AngleB: before.AngleB != after.AngleB, Texts: []TextChange{},
		Languages:    !slices.Equal(before.ordered().Languages, after.ordered().Languages),
		Instructions: !reflect.DeepEqual(before.Instructions, after.Instructions),
	}
	old := before.textsByKey()
	for key, text := range after.textsByKey() {
		previous, existed := old[key]
		delete(old, key)
		change := ""
		switch {
		case !existed:
			change = "added"
		case previous.Content != text.Content:
			change = "edited"
		case !reflect.DeepEqual(previous, text):
			change = "checked"
		default:
			continue
		}
		changes.Texts = append(changes.Texts, TextChange{key.language, key.variant, change})
	}
	for key := range old {
		changes.Texts = append(changes.Texts, TextChange{key.language, key.variant, "removed"})
	}
	slices.SortFunc(changes.Texts, func(a, b TextChange) int {
		return cmp.Or(cmp.Compare(a.Language, b.Language), cmp.Compare(a.Variant, b.Variant))
	})
	return changes
}

// textsByKey names the rule of every text, like ordered does. Editing only the
// rule would otherwise look like a judgement about the texts.
func (d Draft) textsByKey() map[textKey]Text {
	texts := map[textKey]Text{}
	for _, text := range d.ordered().Texts {
		texts[textKey{text.Language, text.Variant}] = text
	}
	return texts
}
