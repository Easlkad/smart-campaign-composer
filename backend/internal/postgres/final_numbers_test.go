package postgres

import (
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/delivery"
)

func countFinished(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	counted, err := NewMessages(pool).CountFinished(t.Context())
	if err != nil {
		t.Fatalf("count finished campaigns: %v", err)
	}
	return counted
}

func hasFinalNumbers(t *testing.T, pool *pgxpool.Pool, id string) bool {
	t.Helper()
	var saved bool
	if err := pool.QueryRow(t.Context(), `SELECT final_messages IS NOT NULL FROM campaigns WHERE id = $1`, id).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	return saved
}

// expectRightList compares every campaign of the list with its messages.
func expectRightList(t *testing.T, pool *pgxpool.Pool, when string) {
	t.Helper()
	list, err := NewCampaigns(pool).List(t.Context(), 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range list {
		const query = `
			SELECT
				(SELECT count(*) FROM messages WHERE campaign_id = $1) + (SELECT coalesce(sum(size), 0) FROM recipient_parts WHERE campaign_id = $1),
				(SELECT count(*) FROM messages WHERE campaign_id = $1 AND status IN ('pending', 'sending'))
					+ (SELECT coalesce(sum(size), 0) FROM recipient_parts WHERE campaign_id = $1 AND set_aside_at IS NULL),
				(SELECT count(*) FROM messages WHERE campaign_id = $1 AND status = 'sent')`
		var all, waiting, sent int
		if err := pool.QueryRow(t.Context(), query, got.ID).Scan(&all, &waiting, &sent); err != nil {
			t.Fatal(err)
		}
		if got.Messages != all || got.Waiting != waiting || got.Sent != sent {
			t.Errorf("%s: the list says %d, %d waiting, %d sent, but there are %d, %d, %d",
				when, got.Messages, got.Waiting, got.Sent, all, waiting, sent)
		}
	}
}

// sendAll finishes everything that is waiting.
func sendAll(t *testing.T, messages *Messages) {
	t.Helper()
	for _, channel := range delivery.Channels {
		for _, message := range claim(t, messages, channel) {
			finish(t, messages, message, delivery.Result{Status: delivery.Sent})
		}
	}
}

func TestOnlyFinishedCampaignsAreCounted(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	createCampaign(t, NewCampaigns(pool), everyone) // A draft is never counted.
	id := approveFor(t, pool)
	step := func(name string, want int) {
		t.Helper()
		if counted := countFinished(t, pool); counted != want {
			t.Errorf("%s: counted %d campaigns, want %d", name, counted, want)
		}
		expectRightList(t, pool, name)
	}

	step("everything is waiting", 0)
	sending := claim(t, messages, delivery.SMS)[0]
	for _, message := range claim(t, messages, delivery.Email) {
		finish(t, messages, message, delivery.Result{Status: delivery.Failed, Reason: delivery.ReasonRejected})
	}
	step("one is being sent", 0)
	finish(t, messages, sending, delivery.Result{Status: delivery.Pending, Reason: delivery.ReasonThrottled, RetryIn: time.Hour})
	step("one is tried again later", 0)
	execute(t, pool, `UPDATE messages SET next_attempt_at = now()`)
	sendAll(t, messages)
	expectRightList(t, pool, "finished, but not counted yet")
	step("finished", 1)
	if !hasFinalNumbers(t, pool, id) {
		t.Error("the numbers were not saved")
	}
	step("finished for a while", 0)
}

func TestAStoppedCampaignIsCounted(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	id := approveFor(t, pool)
	finish(t, messages, claim(t, messages, delivery.SMS)[0], delivery.Result{Status: delivery.Sent})
	stop(t, pool, id)
	if countFinished(t, pool) != 0 {
		t.Error("counted before everything was cancelled")
	}
	expectRightList(t, pool, "while it stops")
	cancelAll(t, messages)
	if countFinished(t, pool) != 1 {
		t.Error("the stopped campaign was not counted")
	}
	expectRightList(t, pool, "after the stop")
}

// An unknown message may still change, although nobody waits for it.
func TestALateResultRemovesTheFinalNumbers(t *testing.T) {
	for _, tt := range []struct {
		name     string
		late     delivery.Result
		finished bool
	}{
		{"delivered after all", delivery.Result{Status: delivery.Sent}, true},
		{"to be sent again", delivery.Result{Status: delivery.Pending, Reason: delivery.ReasonUnavailable}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool := newSegmentTestPool(t)
			messages := NewMessages(pool)
			id := approveFor(t, pool)
			late := loseAWorker(t, pool)
			if countFinished(t, pool) != 1 {
				t.Fatal("not counted")
			}
			expectRightList(t, pool, "unknown")

			finish(t, messages, late, tt.late)
			expectRightList(t, pool, "right after the late result")
			if hasFinalNumbers(t, pool, id) {
				t.Error("the old numbers are still there")
			}
			if counted := countFinished(t, pool); (counted == 1) != tt.finished {
				t.Errorf("counted %d campaigns", counted)
			}
			expectRightList(t, pool, "counted again")
		})
	}
}

// loseAWorker finishes a campaign but for one message, whose worker is late.
func loseAWorker(t *testing.T, pool *pgxpool.Pool) delivery.Message {
	t.Helper()
	messages := NewMessages(pool)
	late := claim(t, messages, delivery.SMS)[0]
	execute(t, pool, `UPDATE messages SET lease_until = now() - interval '1 second' WHERE status = 'sending'`)
	if _, err := messages.Recover(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	sendAll(t, messages)
	return late
}

func TestARepairedPartRemovesTheFinalNumbers(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 20)
	breakPeople(t, pool, `phone IN ('k7', 'k8')`)
	id := approveOnly(t, pool)
	for range maxDataFailures {
		failToPrepare(t, pool)
		endPauses(t, pool)
		expectRightList(t, pool, "while the part fails")
		if countFinished(t, pool) != 0 && !hasFinalNumbers(t, pool, id) {
			t.Error("counted something else")
		}
	}
	messages := NewMessages(pool)
	sendAll(t, messages)
	countFinished(t, pool)
	if !hasFinalNumbers(t, pool, id) {
		t.Fatal("people who were set aside keep the campaign open")
	}
	expectRightList(t, pool, "set aside")

	execute(t, pool, `UPDATE customers SET broken = false`)
	execute(t, pool, `UPDATE recipient_parts SET set_aside_at = NULL, failures = 0, retry_at = now()`)
	expectRightList(t, pool, "repaired")
	if countFinished(t, pool) != 0 {
		t.Error("counted again although nothing had changed")
	}
	prepareAll(t, pool)
	expectRightList(t, pool, "prepared after the repair")
	if hasFinalNumbers(t, pool, id) {
		t.Error("the old numbers are still there")
	}
	sendAll(t, messages)
	countFinished(t, pool)
	expectRightList(t, pool, "sent after the repair")
}

// The count has read the messages, but not saved its result, when a late result
// arrives. Whoever comes second must win.
func TestALateResultDuringTheCount(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	id := approveFor(t, pool)
	late := loseAWorker(t, pool)

	count, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer count.Rollback(t.Context())
	if _, err := count.Exec(t.Context(), `SELECT FROM campaigns WHERE id = $1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- messages.Finish(t.Context(), late, delivery.Result{Status: delivery.Sent}) }()
	waitForLock(t, pool)
	if counted := countFinished(t, pool); counted != 0 {
		t.Error("a second worker counted at the same time")
	}
	const save = `
		UPDATE campaigns SET (final_messages, final_sent) =
			(SELECT count(*), count(*) FILTER (WHERE status = 'sent') FROM messages WHERE campaign_id = $1)
		WHERE id = $1`
	if _, err := count.Exec(t.Context(), save, id); err != nil {
		t.Fatal(err)
	}
	if err := count.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	expectRightList(t, pool, "after the late result")
}

// waitForLock returns as soon as somebody waits for a lock of somebody else.
func waitForLock(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for range 200 {
		var waiting bool
		const query = `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`
		if err := pool.QueryRow(t.Context(), query).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("nobody waits for the count")
}

func TestCountingDoesNotWaitForAChange(t *testing.T) {
	pool := newSegmentTestPool(t)
	id := approveFor(t, pool)
	loseAWorker(t, pool)

	change, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer change.Rollback(t.Context())
	var campaignID pgtype.UUID
	if err := campaignID.Scan(id); err != nil {
		t.Fatal(err)
	}
	if err := forgetFinalNumbers(t.Context(), change, campaignID); err != nil {
		t.Fatal(err)
	}
	if _, err := change.Exec(t.Context(), `UPDATE messages SET status = 'sent' WHERE status = 'unknown'`); err != nil {
		t.Fatal(err)
	}
	if countFinished(t, pool) != 0 {
		t.Error("counted without the change that is being made")
	}
	if err := change.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if countFinished(t, pool) != 1 {
		t.Error("not counted after the change")
	}
	expectRightList(t, pool, "after the change")
}

// Everything at once: sending, late results, repairs and several counters.
func TestTheListIsRightWhateverHappensAtOnce(t *testing.T) {
	const people = 300
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, people)
	messages := NewMessages(pool)
	id := approveOnly(t, pool)
	execute(t, pool, `UPDATE recipient_parts SET set_aside_at = now()`)
	// The same people in many small parts, which are repaired one by one.
	execute(t, pool, `
		INSERT INTO recipient_parts (campaign_id, channel, language, variant, position, customer_ids, set_aside_at)
		SELECT campaign_id, channel, language, variant, n, customer_ids[n * 10 + 1 : n * 10 + 10], now()
		FROM recipient_parts, generate_series(0, 29) n;
		DELETE FROM recipient_parts WHERE size > 10`)

	var workers, counters sync.WaitGroup
	done := make(chan struct{})
	for range 3 {
		counters.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				if _, err := messages.CountFinished(t.Context()); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	for range 3 {
		workers.Go(func() {
			for range 10 {
				const repair = `UPDATE recipient_parts SET set_aside_at = NULL WHERE id = (
					SELECT id FROM recipient_parts WHERE set_aside_at IS NOT NULL LIMIT 1 FOR UPDATE SKIP LOCKED)`
				if _, err := pool.Exec(t.Context(), repair); err != nil {
					t.Error(err)
				}
				if _, err := messages.Prepare(t.Context()); err != nil {
					t.Error(err)
				}
				batch, err := messages.Claim(t.Context(), delivery.SMS, 10)
				if err != nil {
					t.Error(err)
				}
				for _, message := range batch.Messages {
					// First nobody knows, and a moment later it was delivered after all.
					for _, status := range []delivery.Status{delivery.Unknown, delivery.Sent} {
						if err := messages.Finish(t.Context(), message, delivery.Result{Status: status}); err != nil {
							t.Error(err)
						}
						time.Sleep(rand.N(2 * time.Millisecond))
					}
				}
			}
		})
	}
	workers.Wait()
	close(done)
	counters.Wait()
	expectRightList(t, pool, "right after everything")
	prepareAll(t, pool)
	sendAll(t, messages)
	countFinished(t, pool)
	expectRightList(t, pool, "in the end")
	if !hasFinalNumbers(t, pool, id) {
		t.Error("the campaign was not counted in the end")
	}
	assertRowCount(t, pool, "messages WHERE status = 'sent'", people)
}

func TestFinalNumbersComeBackAfterARollback(t *testing.T) {
	const beforeFinalNumbers = 20
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	id := approveFor(t, pool)
	sendAll(t, messages)
	countFinished(t, pool)

	migrator := newTestMigrator(t)
	if _, err := migrator.DownTo(t.Context(), beforeFinalNumbers); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Connections still know the table as it was before.
	pool.Reset()
	if hasFinalNumbers(t, pool, id) {
		t.Error("the numbers outlived their columns")
	}
	expectRightList(t, pool, "before they are counted again")
	if countFinished(t, pool) != 1 {
		t.Error("not counted again")
	}
	expectRightList(t, pool, "counted again")
}
