package postgres

import (
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/delivery"
)

// approveTest sends two Turkish texts to everybody.
func approveTest(t *testing.T, pool *pgxpool.Pool, scheduledAt *time.Time) string {
	t.Helper()
	draft := testDraft()
	draft.Texts = []campaign.Text{turkishText, turkishTextB}
	campaigns := NewCampaigns(pool)
	id := createCampaign(t, campaigns, draft).ID
	approval := campaign.Approval{Version: 1, ScheduledAt: scheduledAt, FallbacksAccepted: []string{"en"}}
	if _, err := campaigns.Approve(t.Context(), id, testUser, approval); err != nil {
		t.Fatal(err)
	}
	return id
}

// expectTurns walks through the queue of SMS until one text is used up. Until
// then neither may ever be ahead by more than a few messages.
func expectTurns(t *testing.T, pool *pgxpool.Pool, campaignID string, tolerance int) {
	t.Helper()
	var ahead, walked int
	err := pool.QueryRow(t.Context(), `
		WITH queue AS (
			SELECT count(*) FILTER (WHERE variant = 'a') OVER w AS a, count(*) FILTER (WHERE variant = 'b') OVER w AS b,
				count(*) FILTER (WHERE variant = 'a') OVER () AS all_a, count(*) FILTER (WHERE variant = 'b') OVER () AS all_b
			FROM messages WHERE campaign_id = $1 AND channel = 'sms'
			WINDOW w AS (ORDER BY (claims = 0), next_attempt_at, id)
		)
		SELECT max(abs(a - b)), count(*) FROM queue WHERE a < all_a AND b < all_b`, campaignID).Scan(&ahead, &walked)
	if err != nil || ahead > tolerance || walked == 0 {
		t.Errorf("one text is ahead by %d within %d messages, error %v, want at most %d", ahead, walked, err, tolerance)
	}
}

func TestTheTextsOfATestTakeTurns(t *testing.T) {
	pool := newTestPool(t)
	addRecipients(t, pool, 2*partSize+600) // Two parts for each text.
	id := approveTest(t, pool, nil)
	assertRowCount(t, pool, "recipient_parts", 8)
	prepareAll(t, pool)
	expectTurns(t, pool, id, 1)
}

// Halving a broken part must not send its people to the front.
func TestABrokenPartKeepsTheTurns(t *testing.T) {
	pool := newTestPool(t)
	addRecipients(t, pool, 400)
	breakPeople(t, pool, "phone IN ('many7', 'many300')")
	id := approveTest(t, pool, nil)
	for {
		prepared, err := NewMessages(pool).Prepare(t.Context())
		if err == nil && prepared.Messages == 0 {
			break
		}
		endPauses(t, pool)
	}
	assertRowCount(t, pool, "messages WHERE channel = 'sms'", 398)
	expectTurns(t, pool, id, 3)
}

func TestATestKeepsItsSchedule(t *testing.T) {
	pool := newTestPool(t)
	addRecipients(t, pool, 2*partSize+600)
	at := time.Now().Add(time.Hour).Truncate(time.Microsecond)
	id := approveTest(t, pool, &at)
	prepareAll(t, pool)

	expectDue(t, NewMessages(pool), false)
	expectTurns(t, pool, id, 1)
	var first, last time.Time
	if err := pool.QueryRow(t.Context(), "SELECT min(next_attempt_at), max(next_attempt_at) FROM messages").Scan(&first, &last); err != nil {
		t.Fatal(err)
	}
	if first.Before(at) || last.After(at.Add(2*partSize*time.Microsecond)) {
		t.Errorf("due from %s to %s, want right after %s", first, last, at)
	}
}

func TestTestsShareTheQueueAndSendRetriesFirst(t *testing.T) {
	pool := newTestPool(t)
	addRecipients(t, pool, 100)
	messages := NewMessages(pool)
	first, second := approveTest(t, pool, nil), approveTest(t, pool, nil)
	prepareAll(t, pool)

	// Ten places for each campaign, five of them for each text.
	batch := claimPlaces(t, messages, 20)
	for _, id := range []string{first, second} {
		for _, variant := range []content.Variant{content.A, content.B} {
			assertRowCount(t, pool, fmt.Sprintf("messages WHERE status = 'sending' AND campaign_id = '%s' AND variant = '%s'", id, variant), 5)
		}
	}

	taken := map[string]bool{}
	for _, message := range batch {
		taken[message.ID] = true
		finish(t, messages, message, delivery.Result{Status: delivery.Pending})
	}
	for _, message := range claimPlaces(t, messages, 20) {
		if !taken[message.ID] {
			t.Errorf("message %s left before the retries", message.ID)
		}
	}
}
