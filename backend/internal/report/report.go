// Package report tells what became of the messages of all campaigns.
package report

import (
	"cmp"
	"slices"
	"time"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
)

// TimeZone decides on which day something has happened.
const TimeZone = "Europe/Istanbul"

// Period has both of its days included. Days are midnights in UTC.
type Period struct{ From, To time.Time }

// Days returns the length.
func (p Period) Days() int { return int(p.To.Sub(p.From)/(24*time.Hour)) + 1 }

// Previous is the period of the same length right before this one.
func (p Period) Previous() Period {
	return Period{From: p.From.AddDate(0, 0, -p.Days()), To: p.From.AddDate(0, 0, -1)}
}

func (p Period) contains(day time.Time) bool { return !day.Before(p.From) && !day.After(p.To) }

// Outcome is what became of a message in the end.
type Outcome string

const (
	Sent Outcome = "sent"
	// Cancelled messages were not sent because somebody stopped the campaign.
	Cancelled Outcome = "cancelled"
	Failed    Outcome = "failed"
	Skipped   Outcome = "skipped"
	Unknown   Outcome = "unknown"
)

// Outcomes are the numbers of one channel.
type Outcomes struct {
	Sent      int `json:"sent"`
	Cancelled int `json:"cancelled"`
	Failed    int `json:"failed"`
	Skipped   int `json:"skipped"`
	Unknown   int `json:"unknown"`
}

// Channels are the outcomes of both channels.
type Channels struct {
	SMS   Outcomes `json:"sms"`
	Email Outcomes `json:"email"`
}

// Add counts messages with the same outcome.
func (c *Channels) Add(channel delivery.Channel, outcome Outcome, count int) {
	outcomes := &c.SMS
	if channel == delivery.Email {
		outcomes = &c.Email
	}
	switch outcome {
	case Sent:
		outcomes.Sent += count
	case Cancelled:
		outcomes.Cancelled += count
	case Failed:
		outcomes.Failed += count
	case Skipped:
		outcomes.Skipped += count
	case Unknown:
		outcomes.Unknown += count
	}
}

// Count is how many messages have had the same outcome on the same day.
type Count struct {
	Day     time.Time
	Channel delivery.Channel
	Outcome Outcome
	Reason  string
	Count   int
}

type Totals struct {
	// Campaigns have at least one message with an outcome in the period.
	Campaigns int `json:"campaigns"`
	Channels
}

// SentOnDay counts only the messages that were sent.
type SentOnDay struct {
	Day   string `json:"day"`
	SMS   int    `json:"sms"`
	Email int    `json:"email"`
}

type ReasonCount struct {
	Channel delivery.Channel `json:"channel"`
	Status  Outcome          `json:"status"`
	Reason  string           `json:"reason"`
	Count   int              `json:"count"`
}

// Freshness tells how old the numbers of a report are.
type Freshness struct {
	// AsOf is the time of the oldest count that may have changed since then.
	AsOf time.Time
	// Uncounted campaigns have begun, but are in no number yet.
	Uncounted int
}

type Summary struct {
	From      string        `json:"from"`
	To        string        `json:"to"`
	AsOf      time.Time     `json:"as_of"`
	Uncounted int           `json:"uncounted_campaigns"`
	Totals    Totals        `json:"totals"`
	Previous  Totals        `json:"previous"`
	Days      []SentOnDay   `json:"days"`
	Reasons   []ReasonCount `json:"reasons"`
}

// Campaigns is the number of campaigns with an outcome in each period.
type Campaigns struct{ Current, Previous int }

// Summarize adds up the counts of a period and the one before it. All numbers
// come from the same counts, so they fit together.
func Summarize(period Period, counts []Count, campaigns Campaigns, freshness Freshness) Summary {
	summary := Summary{
		From: period.From.Format(time.DateOnly), To: period.To.Format(time.DateOnly),
		AsOf: freshness.AsOf, Uncounted: freshness.Uncounted,
		Totals: Totals{Campaigns: campaigns.Current}, Previous: Totals{Campaigns: campaigns.Previous},
		Days: make([]SentOnDay, period.Days()), Reasons: []ReasonCount{},
	}
	for i := range summary.Days {
		summary.Days[i].Day = period.From.AddDate(0, 0, i).Format(time.DateOnly)
	}
	reasons := map[ReasonCount]int{}
	for _, count := range counts {
		if !period.contains(count.Day) {
			summary.Previous.Add(count.Channel, count.Outcome, count.Count)
			continue
		}
		summary.Totals.Add(count.Channel, count.Outcome, count.Count)
		switch count.Outcome {
		case Sent:
			day := &summary.Days[Period{From: period.From, To: count.Day}.Days()-1]
			if count.Channel == delivery.SMS {
				day.SMS += count.Count
			} else {
				day.Email += count.Count
			}
		case Failed, Skipped, Unknown:
			reasons[ReasonCount{Channel: count.Channel, Status: count.Outcome, Reason: count.Reason}] += count.Count
		}
	}
	for reason, count := range reasons {
		reason.Count = count
		summary.Reasons = append(summary.Reasons, reason)
	}
	slices.SortFunc(summary.Reasons, func(a, b ReasonCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Channel, b.Channel), cmp.Compare(a.Status, b.Status), cmp.Compare(a.Reason, b.Reason))
	})
	return summary
}

// CampaignOutcomes has only the numbers of the period, not of the whole campaign.
type CampaignOutcomes struct {
	ID      string         `json:"id"`
	Brief   string         `json:"brief"`
	State   campaign.State `json:"state"`
	LastDay string         `json:"last_day"`
	Channels
}

// Page is a part of the campaigns of a period, the newest first.
type Page struct {
	AsOf      time.Time
	Campaigns []CampaignOutcomes
	// Previous and Next are nil when there is nothing in that direction.
	Previous, Next *campaign.Cursor
}

// Current is what goes on right now.
type Current struct {
	AsOf time.Time `json:"as_of"`
	// Sending includes campaigns that were stopped and still have messages.
	Sending   Group `json:"sending"`
	Awaiting  Group `json:"awaiting"`
	Scheduled Group `json:"scheduled"`
}

// Group shows only the first of its campaigns.
type Group struct {
	Total     int    `json:"total"`
	Campaigns []Line `json:"campaigns"`
}

// Line has only the time that matters in its group.
type Line struct {
	ID          string         `json:"id"`
	Brief       string         `json:"brief"`
	State       campaign.State `json:"state"`
	ApprovedAt  *time.Time     `json:"approved_at,omitzero"`
	RequestedAt *time.Time     `json:"approval_requested_at,omitzero"`
	ScheduledAt *time.Time     `json:"scheduled_at,omitzero"`
}
