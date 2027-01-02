package postgres

import (
	"errors"
	"reflect"
	"testing"

	"smart-campaign-composer/internal/campaign"
)

func TestProgress(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	id := createCampaign(t, campaigns, everyone).ID

	if _, err := campaigns.Progress(t.Context(), id); !errors.Is(err, campaign.ErrNotApproved) {
		t.Errorf("draft: got error %v", err)
	}
	if _, err := campaigns.Progress(t.Context(), "nope"); !errors.Is(err, campaign.ErrNotFound) {
		t.Errorf("missing campaign: got error %v", err)
	}
	if _, err := campaigns.Approve(t.Context(), id, testUser, campaign.Approval{Version: 1, GapsAccepted: true}); err != nil {
		t.Fatal(err)
	}
	prepareAll(t, pool)

	// The fixture has consent for one sms and three emails.
	setStatus := func(name, channel, status, reason string) {
		t.Helper()
		_, err := pool.Exec(t.Context(), `
			UPDATE messages SET status = $3, reason = nullif($4, '')
			WHERE channel = $2 AND customer_id = (SELECT id FROM customers WHERE first_name = $1)`,
			name, channel, status, reason)
		if err != nil {
			t.Fatal(err)
		}
	}
	setStatus("Ada", "sms", "sent", "")
	setStatus("Ada", "email", "skipped", "no_consent")
	setStatus("Bora", "email", "pending", "throttled")
	setStatus("Derya", "email", "unknown", "no_answer")

	got, err := campaigns.Progress(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	want := campaign.Progress{
		Started: true,
		SMS:     campaign.ChannelProgress{Sent: 1, Reasons: map[string]int{}},
		Email: campaign.ChannelProgress{
			Waiting: 1, Skipped: 1, Unknown: 1, Reasons: map[string]int{"no_consent": 1, "no_answer": 1},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	setStatus("Bora", "email", "sent", "")
	if got, err := campaigns.Progress(t.Context(), id); err != nil || !got.Finished {
		t.Errorf("got %+v and error %v, want a finished campaign", got, err)
	}
}
