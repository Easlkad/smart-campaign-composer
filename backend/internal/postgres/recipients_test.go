package postgres

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
)

func prepare(t *testing.T, pool *pgxpool.Pool) delivery.Prepared {
	t.Helper()
	prepared, err := NewMessages(pool).Prepare(t.Context())
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	return prepared
}

// prepareAll does what the workers do right after an approval.
func prepareAll(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for prepare(t, pool).Messages > 0 {
	}
}

// approveOnly leaves the recipients without messages.
func approveOnly(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	campaigns := NewCampaigns(pool)
	draft := everyone
	draft.Rule.Conditions = append(draft.Rule.Conditions, fromRize)
	id := createCampaign(t, campaigns, draft).ID
	if _, err := campaigns.Approve(t.Context(), id, testUser, campaign.Approval{Version: 1}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	return id
}

func countCustomersTwice(t *testing.T, pool *pgxpool.Pool) (all, different int) {
	t.Helper()
	err := pool.QueryRow(t.Context(), `SELECT count(*), count(DISTINCT (campaign_id, customer_id, channel)) FROM messages`).Scan(&all, &different)
	if err != nil {
		t.Fatal(err)
	}
	return all, different
}

func TestEveryNumberIncludesWhatIsStillToBePrepared(t *testing.T) {
	const people = 2*partSize + 500
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	addCustomersFromRize(t, pool, people)
	id := approveOnly(t, pool)

	expect := func(preparing int) {
		t.Helper()
		got := progressOf(t, pool, id)
		if got.SMS.Preparing != preparing || got.SMS.Waiting != people-preparing || got.Finished {
			t.Errorf("progress: got %+v, want %d of %d preparing", got, preparing, people)
		}
		if approved, err := campaigns.Get(t.Context(), id); err != nil || approved.Messages != (campaign.MessageCount{SMS: people}) {
			t.Errorf("campaign: got %+v, error %v", approved.Messages, err)
		}
		if list, err := campaigns.List(t.Context(), 10); err != nil || list[0].Messages != people || list[0].Waiting != people {
			t.Errorf("list: got %+v, error %v", list, err)
		}
		backlog, err := NewMessages(pool).Backlog(t.Context())
		if err != nil || backlog[delivery.SMS].Preparing != preparing || backlog[delivery.SMS].Due != people-preparing {
			t.Errorf("backlog: got %+v, error %v", backlog, err)
		}
	}
	expect(people)
	prepare(t, pool)
	expect(people - partSize)
	prepareAll(t, pool)
	expect(0)
}

// The viewers count while the workers write.
func TestTheSumIsRightAtEveryMoment(t *testing.T) {
	const people = 20 * partSize
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, people)
	id := approveOnly(t, pool)

	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for {
				prepared, err := NewMessages(pool).Prepare(t.Context())
				if err != nil {
					t.Error(err)
				}
				if err != nil || prepared.Messages == 0 {
					return
				}
			}
		})
	}
	between := 0
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		got := progressOf(t, pool, id).SMS
		if got.Open() != people {
			t.Fatalf("got %+v, want %d together", got, people)
		}
		if got.Preparing > 0 && got.Waiting > 0 {
			between++
		}
		if got.Preparing == 0 {
			break
		}
	}
	workers.Wait()
	if between == 0 {
		t.Error("the numbers were never read in between")
	}
	if all, different := countCustomersTwice(t, pool); all != people || different != people {
		t.Errorf("got %d messages for %d people, want %d", all, different, people)
	}
}

func TestACrashWhilePreparingLosesNobody(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 30)
	id := approveOnly(t, pool)

	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	part, err := takePart(t.Context(), tx)
	if err != nil {
		t.Fatal(err)
	}
	if prepared, err := writePart(t.Context(), tx, part); err != nil || prepared.Messages != 30 {
		t.Fatalf("got %+v, error %v, want 30", prepared, err)
	}
	// Another worker passes over the part, and then the first one disappears.
	if other := prepare(t, pool); other.Messages != 0 {
		t.Errorf("two workers prepared the same part: %+v", other)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := progressOf(t, pool, id).SMS; got.Preparing != 30 || got.Waiting != 0 {
		t.Errorf("after the crash: got %+v, want 30 preparing", got)
	}
	if again := prepare(t, pool); again.Messages != 30 {
		t.Errorf("got %+v, want the same 30", again)
	}
}

func TestASmallCampaignIsPreparedBeforeTheRestOfABigOne(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 3*partSize)
	approveOnly(t, pool)
	prepare(t, pool)
	small := createCampaign(t, NewCampaigns(pool), everyone).ID
	execute(t, pool, `UPDATE customers SET city = 'Ordu' WHERE city = 'Rize'; UPDATE campaigns SET rule = '{"conditions":[{"type":"city","cities":["Ankara"]}]}' WHERE id = '`+small+`'`)
	if _, err := NewCampaigns(pool).Approve(t.Context(), small, testUser, campaign.Approval{Version: 1}); err != nil {
		t.Fatal(err)
	}

	prepare(t, pool) // One channel each.
	prepare(t, pool)
	if got := progressOf(t, pool, small); got.SMS.Preparing+got.Email.Preparing != 0 || got.SMS.Waiting+got.Email.Waiting == 0 {
		t.Errorf("got %+v, want the small campaign to be prepared", got)
	}
}

func TestTheRecipientsAreFixedByTheApproval(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 10)
	id := approveOnly(t, pool)
	execute(t, pool, `
		WITH late AS (INSERT INTO customers (first_name, last_name, email, phone, city) VALUES ('Geç', 'K', 'late@example.com', 'late', 'Rize') RETURNING id)
		INSERT INTO channel_consents (customer_id, channel, granted) SELECT id, 'sms', true FROM late`)
	execute(t, pool, `DELETE FROM channel_consents WHERE customer_id = (SELECT id FROM customers WHERE phone = 'k1'); DELETE FROM customers WHERE phone = 'k1'`)

	prepareAll(t, pool)
	if got := progressOf(t, pool, id).SMS; got.Waiting != 9 || got.Preparing != 0 {
		t.Errorf("got %+v, want nobody new and no deleted customer", got)
	}
}

func TestAStopWhileMessagesArePrepared(t *testing.T) {
	const people = 3 * partSize
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	addCustomersFromRize(t, pool, people)
	id := approveOnly(t, pool)
	prepare(t, pool)
	stop(t, pool, id)

	cancelAll(t, messages)
	got := progressOf(t, pool, id)
	if got.Finished || got.SMS.Skipped != partSize || got.SMS.Preparing != people-partSize {
		t.Errorf("got %+v, want the rest to be preparing still", got)
	}
	assertRowCount(t, pool, "campaigns WHERE stop_completed_at IS NOT NULL", 0)

	if prepared := prepare(t, pool); prepared.Cancelled != partSize {
		t.Errorf("got %+v, want every message to be cancelled", prepared)
	}
	if late := claim(t, messages, delivery.SMS); len(late) != 0 {
		t.Errorf("%d messages were taken after the stop", len(late))
	}
	prepareAll(t, pool)
	cancelAll(t, messages)
	got = progressOf(t, pool, id)
	if !got.Finished || got.SMS.Reasons[delivery.ReasonCampaignStopped] != people {
		t.Errorf("got %+v, want %d cancelled messages", got, people)
	}
	assertRowCount(t, pool, "campaigns WHERE stop_completed_at IS NOT NULL", 1)
}

func TestStopPrepareAndClaimAtTheSameTime(t *testing.T) {
	const people = 12 * partSize
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	addCustomersFromRize(t, pool, people)
	id := approveOnly(t, pool)

	working, finishWork := context.WithCancel(t.Context())
	defer finishWork()
	var mutex sync.Mutex
	taken := 0
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() {
			for working.Err() == nil {
				if _, err := messages.Prepare(t.Context()); err != nil {
					t.Error(err)
				}
			}
		})
		workers.Go(func() {
			for working.Err() == nil {
				if _, err := messages.CancelStopped(t.Context()); err != nil {
					t.Error(err)
				}
			}
		})
		workers.Go(func() {
			for working.Err() == nil {
				batch, err := messages.Claim(t.Context(), delivery.SMS, 7)
				if err != nil {
					t.Error(err)
				}
				for _, message := range batch.Messages {
					if err := messages.Finish(t.Context(), message, delivery.Result{Status: delivery.Sent}); err != nil {
						t.Error(err)
					}
				}
				mutex.Lock()
				taken += len(batch.Messages)
				mutex.Unlock()
			}
		})
	}
	for progressOf(t, pool, id).SMS.Waiting == 0 && t.Context().Err() == nil {
	}
	stop(t, pool, id)
	for deadline := time.Now().Add(20 * time.Second); !progressOf(t, pool, id).Finished && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	finishWork()
	workers.Wait()
	cancelAll(t, messages)

	got := progressOf(t, pool, id).SMS
	if got.Sent != taken || got.Sent+got.Reasons[delivery.ReasonCampaignStopped] != people || got.Open() != 0 {
		t.Errorf("got %+v and %d taken messages, want %d together", got, taken, people)
	}
	assertRowCount(t, pool, "campaigns WHERE stop_completed_at IS NOT NULL", 1)
	if all, different := countCustomersTwice(t, pool); all != people || different != people {
		t.Errorf("got %d messages for %d people, want %d", all, different, people)
	}
}

func TestPreparedMessagesKeepTheSchedule(t *testing.T) {
	pool := newSegmentTestPool(t)
	scheduleFor(t, pool, time.Now().Add(time.Hour))
	assertRowCount(t, pool, `messages JOIN campaigns c ON c.id = campaign_id
		WHERE next_attempt_at BETWEEN scheduled_at AND scheduled_at + interval '10 microseconds'`, 4)
}

func TestARollbackTurnsTheRestIntoMessages(t *testing.T) {
	const beforeParts = 16
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, partSize+10)
	approveOnly(t, pool)
	stop(t, pool, approveOnly(t, pool))
	prepare(t, pool)

	if _, err := newTestMigrator(t).DownTo(t.Context(), beforeParts); err != nil {
		t.Fatal(err)
	}
	assertRowCount(t, pool, "messages WHERE status = 'pending'", partSize+10)
	assertRowCount(t, pool, "messages WHERE reason = 'campaign_stopped' AND finished_at IS NOT NULL", partSize+10)
}
