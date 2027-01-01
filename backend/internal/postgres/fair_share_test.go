package postgres

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/delivery"
)

// claimedBy counts the SMS of each campaign that are being sent.
func claimedBy(t *testing.T, pool *pgxpool.Pool) map[string]int {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT campaign_id::text, count(*) FROM messages WHERE channel = 'sms' AND status = 'sending' GROUP BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var id string
		var count int
		if err := rows.Scan(&id, &count); err != nil {
			t.Fatal(err)
		}
		counts[id] = count
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return counts
}

func claimPlaces(t *testing.T, messages *Messages, places int) []delivery.Message {
	t.Helper()
	batch, err := messages.Claim(t.Context(), delivery.SMS, places)
	if err != nil {
		t.Fatal(err)
	}
	return batch.Messages
}

func TestCampaignsShareABatch(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 50)
	messages := NewMessages(pool)
	earlier, later := approveFor(t, pool, fromRize), approveFor(t, pool, fromRize)

	claimPlaces(t, messages, 10)
	if got := claimedBy(t, pool); got[earlier] != 5 || got[later] != 5 {
		t.Errorf("got %v, want 5 places for each", got)
	}
	// Nine places cannot be divided by two, but nobody may lose more than one.
	claimPlaces(t, messages, 9)
	if got := claimedBy(t, pool); got[earlier]+got[later] != 19 || max(got[earlier], got[later]) != 10 {
		t.Errorf("got %v, want 9 and 10", got)
	}
}

func TestPlacesThatACampaignCannotUseGoToTheOthers(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 50)
	messages := NewMessages(pool)
	big := approveFor(t, pool, fromRize)
	small := approveFor(t, pool) // One SMS: for Ada.
	execute(t, pool, `UPDATE messages SET status = 'sent', finished_at = now()
		WHERE channel = 'sms' AND campaign_id = '`+small+`' AND customer_id NOT IN (SELECT id FROM customers WHERE first_name = 'Ada')`)
	scheduleFor(t, pool, time.Now().Add(time.Hour), fromRize)
	stop(t, pool, approveFor(t, pool, fromRize))

	claimPlaces(t, messages, 10)
	if got := claimedBy(t, pool); len(got) != 2 || got[big] != 9 || got[small] != 1 {
		t.Errorf("got %v, want 9 for the big and 1 for the small campaign", got)
	}
}

func TestEveryCampaignGetsItsTurn(t *testing.T) {
	const campaigns, places = 8, 2
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 200)
	messages := NewMessages(pool)
	for range campaigns {
		approveFor(t, pool, fromRize)
	}

	// On average each campaign gets 25 of the 200 places. Fewer than 5 would
	// happen once in a million runs.
	for range 100 {
		if got := claimPlaces(t, messages, places); len(got) != places {
			t.Fatalf("got %d messages for %d places", len(got), places)
		}
	}
	got := claimedBy(t, pool)
	for id, count := range got {
		if count < 5 {
			t.Errorf("campaign %s got %d of 200 places", id, count)
		}
	}
	if len(got) != campaigns {
		t.Errorf("only %d of %d campaigns got a place", len(got), campaigns)
	}
}

func TestARetryGoesFirstWithinItsCampaign(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 50)
	messages := NewMessages(pool)
	approveFor(t, pool, fromRize)
	retried := claimPlaces(t, messages, 1)[0]
	finish(t, messages, retried, delivery.Result{Status: delivery.Pending})
	approveFor(t, pool, fromRize)

	for _, message := range claimPlaces(t, messages, 2) {
		if message.ID == retried.ID {
			return
		}
	}
	t.Error("the retry did not get the place of its campaign")
}

// Right after an approval, the statistics know nothing about the campaign yet.
// Postgres must not read all of it to find the first messages.
func TestTheQueueIsFastBeforeTheStatisticsKnowTheCampaign(t *testing.T) {
	for name, othersWait := range map[string]bool{"the others are finished": false, "another one is waiting": true} {
		t.Run(name, func(t *testing.T) {
			pool := newSegmentTestPool(t)
			execute(t, pool, `ALTER TABLE messages SET (autovacuum_enabled = off)`)
			addCustomersFromRize(t, pool, 20_000)
			approveFor(t, pool, fromRize)
			execute(t, pool, `UPDATE messages SET status = 'sent', finished_at = now()`)
			if othersWait {
				approveFor(t, pool)
			}
			execute(t, pool, `VACUUM ANALYZE messages`)
			id := approveFor(t, pool, fromRize)

			for name, query := range map[string]struct {
				sql  string
				args []any
			}{
				"due campaigns": {dueCampaigns, []any{delivery.SMS}},
				"claim":         {claimQuery, []any{delivery.SMS, id, 10, delivery.Lease}},
				"cancel":        {waitingQuery, []any{delivery.SMS, id, 10}},
			} {
				if pages := countPages(t, pool, query.sql, query.args...); pages > 300 {
					t.Errorf("%s reads %d pages to find a few messages", name, pages)
				}
			}
		})
	}
}
