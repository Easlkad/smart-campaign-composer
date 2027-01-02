package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/segment"
)

var fromRize = segment.City{Cities: []string{"Rize"}}

func addCustomersFromRize(t *testing.T, pool *pgxpool.Pool, count int) {
	t.Helper()
	const query = `
		WITH added AS (
			INSERT INTO customers (first_name, last_name, email, phone, city)
			SELECT 'Kişi', 'K', 'k' || n || '@example.com', 'k' || n, 'Rize' FROM generate_series(1, $1::int) n
			RETURNING id
		)
		INSERT INTO channel_consents (customer_id, channel, granted) SELECT id, 'sms', true FROM added`
	if _, err := pool.Exec(t.Context(), query, count); err != nil {
		t.Fatal(err)
	}
}

func stop(t *testing.T, pool *pgxpool.Pool, id string) campaign.Campaign {
	t.Helper()
	stopped, err := NewCampaigns(pool).Stop(t.Context(), id, testUser)
	if err != nil || stopped.StoppedAt == nil {
		t.Fatalf("stop: got %+v, error %v", stopped, err)
	}
	return stopped
}

func cancelOnce(t *testing.T, messages *Messages) int {
	t.Helper()
	cancelled, err := messages.CancelStopped(t.Context())
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	return cancelled
}

func cancelAll(t *testing.T, messages *Messages) {
	t.Helper()
	for cancelOnce(t, messages) > 0 {
	}
}

func expectCompleted(t *testing.T, pool *pgxpool.Pool, id string, want bool) {
	t.Helper()
	var completed bool
	query := `SELECT stop_completed_at IS NOT NULL FROM campaigns WHERE id = $1`
	if err := pool.QueryRow(t.Context(), query, id).Scan(&completed); err != nil {
		t.Fatal(err)
	}
	if completed != want {
		t.Errorf("stop completed: got %t, want %t", completed, want)
	}
}

func progressOf(t *testing.T, pool *pgxpool.Pool, id string) campaign.Progress {
	t.Helper()
	progress, err := NewCampaigns(pool).Progress(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return progress
}

func TestStopAndClaimAtTheSameTime(t *testing.T) {
	const customers = 2000
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, customers)
	id := approveFor(t, pool, fromRize)
	messages := NewMessages(pool)

	var mutex sync.Mutex
	taken := map[string]int{}
	started := make(chan struct{}, 1000)
	working, finishWork := context.WithCancel(t.Context())
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for working.Err() == nil {
				batch, err := messages.Claim(t.Context(), delivery.SMS, 7)
				if err != nil {
					t.Error(err)
					return
				}
				mutex.Lock()
				for _, message := range batch.Messages {
					taken[message.ID]++
				}
				mutex.Unlock()
				select {
				case started <- struct{}{}:
				default:
				}
			}
		})
		workers.Go(func() {
			for working.Err() == nil {
				if _, err := messages.CancelStopped(t.Context()); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	for range 10 {
		<-started
	}
	stop(t, pool, id)
	// A claim that began before the stop may still end after it. One that
	// begins now must not take anything.
	if late := claim(t, messages, delivery.SMS); len(late) != 0 {
		t.Errorf("%d messages were taken after the stop", len(late))
	}
	deadline := time.Now().Add(20 * time.Second)
	for progressOf(t, pool, id).SMS.Skipped+len(snapshot(&mutex, taken)) < customers && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	finishWork()
	workers.Wait()

	got := progressOf(t, pool, id).SMS
	if got.Waiting != len(taken) || got.Reasons[delivery.ReasonCampaignStopped] != customers-len(taken) {
		t.Errorf("got %+v and %d taken messages", got, len(taken))
	}
	if len(taken) == 0 || len(taken) == customers {
		t.Errorf("%d messages were taken, so the stop did not come in between", len(taken))
	}
	for message, count := range taken {
		if count != 1 {
			t.Errorf("message %s was taken %d times", message, count)
		}
	}
}

func snapshot(mutex *sync.Mutex, taken map[string]int) map[string]int {
	mutex.Lock()
	defer mutex.Unlock()
	copied := map[string]int{}
	for id, count := range taken {
		copied[id] = count
	}
	return copied
}

// The stop arrives between the two queries of a claim.
func TestStopInTheMiddleOfAClaim(t *testing.T) {
	pool := newSegmentTestPool(t)
	id := approveFor(t, pool)
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())

	claimed, err := claimDue(t.Context(), tx, delivery.SMS, 10)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("got %d messages, error %v, want 1", len(claimed), err)
	}
	stop(t, pool, id)
	batch, err := checkCustomers(t.Context(), tx, delivery.SMS, claimed[0].CampaignID, claimed)
	if err != nil || len(batch.Messages) != 0 || len(batch.Skipped) != 1 {
		t.Errorf("got %+v, error %v, want one skipped message", batch, err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	expectStates(t, pool, delivery.SMS, "Ada skipped campaign_stopped 0")
}

func TestResultsAfterTheStop(t *testing.T) {
	retry := func(reason string) delivery.Result {
		return delivery.Result{Status: delivery.Pending, Reason: reason, UsedAttempt: true}
	}
	tests := []struct {
		name string
		// earlier is the result of an attempt before the stop.
		earlier *delivery.Result
		result  delivery.Result
		want    string
	}{
		{"delivered", nil, delivery.Result{Status: delivery.Sent}, "Ada sent 0"},
		{"not processed", nil, retry(delivery.ReasonUnavailable), "Ada skipped campaign_stopped 1"},
		{"perhaps delivered", nil, retry(delivery.ReasonNoAnswer), "Ada unknown no_answer 1"},
		{"perhaps delivered before", new(retry(delivery.ReasonNoAnswer)), retry(delivery.ReasonUnavailable), "Ada unknown no_answer 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := newSegmentTestPool(t)
			id := approveFor(t, pool)
			messages := NewMessages(pool)
			if tt.earlier != nil {
				finish(t, messages, claim(t, messages, delivery.SMS)[0], *tt.earlier)
			}
			sending := claim(t, messages, delivery.SMS)[0]
			stop(t, pool, id)
			cancelAll(t, messages)
			expectCompleted(t, pool, id, false)

			finish(t, messages, sending, tt.result)
			expectStates(t, pool, delivery.SMS, tt.want)
			cancelAll(t, messages)
			expectCompleted(t, pool, id, true)
			if progress := progressOf(t, pool, id); !progress.Finished || !progress.Stopped {
				t.Errorf("got %+v, want a finished stop", progress)
			}
		})
	}
}

func TestALostWorkerAfterTheStop(t *testing.T) {
	for _, sendAgain := range []bool{true, false} {
		pool := newSegmentTestPool(t)
		id := approveFor(t, pool)
		messages := NewMessages(pool)
		sending := claim(t, messages, delivery.SMS)[0]
		stop(t, pool, id)
		execute(t, pool, `UPDATE messages SET lease_until = now() - interval '1 second' WHERE status = 'sending'`)

		if recovered, err := messages.Recover(t.Context(), sendAgain); err != nil || recovered != 1 {
			t.Errorf("recovered %d messages, error %v, want 1", recovered, err)
		}
		expectStates(t, pool, delivery.SMS, "Ada unknown worker_lost 1")
		finish(t, messages, sending, delivery.Result{Status: delivery.Sent})
		expectStates(t, pool, delivery.SMS, "Ada sent 1")
	}
}

func TestAnInterruptedStopIsCompletedByAnotherWorker(t *testing.T) {
	const customers = 2*cancelStep + 5
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, customers)
	id := approveFor(t, pool, fromRize)

	first := stop(t, pool, id)
	if cancelled := cancelOnce(t, NewMessages(pool)); cancelled != cancelStep {
		t.Errorf("the first step cancelled %d messages, want %d", cancelled, cancelStep)
	}
	// Everything that the first worker knew is gone now.
	if progress := progressOf(t, pool, id); progress.SMS.Waiting != customers-cancelStep || progress.Finished {
		t.Errorf("got %+v in between", progress)
	}
	if again := stop(t, pool, id); !again.StoppedAt.Equal(*first.StoppedAt) {
		t.Errorf("the second stop moved the time from %v to %v", first.StoppedAt, again.StoppedAt)
	}
	cancelAll(t, NewMessages(pool))
	expectCompleted(t, pool, id, true)
	stop(t, pool, id)
	expectCompleted(t, pool, id, true)
	if got := progressOf(t, pool, id).SMS; got.Skipped != customers || got.Reasons[delivery.ReasonCampaignStopped] != customers {
		t.Errorf("got %+v, want %d cancelled messages", got, customers)
	}
}

func TestAStopLeavesOtherCampaignsAlone(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	stopped, other := approveFor(t, pool), approveFor(t, pool)
	stop(t, pool, stopped)

	// Nothing is cancelled yet, and the stopped campaign is first in the queue.
	batch, err := messages.Claim(t.Context(), delivery.SMS, 1)
	if err != nil || len(batch.Messages) != 1 || len(batch.Skipped) != 0 {
		t.Fatalf("got %+v, error %v, want the message of the other campaign", batch, err)
	}
	if due, err := messages.HasDue(t.Context(), delivery.SMS); err != nil || due {
		t.Errorf("cancelled messages must not count as work: got %t, error %v", due, err)
	}
	cancelAll(t, messages)
	if got := progressOf(t, pool, stopped); got.SMS.Skipped != 1 || got.Email.Skipped != 3 {
		t.Errorf("got stopped campaign %+v", got)
	}
	if got := progressOf(t, pool, other); got.SMS.Waiting != 1 || got.Email.Waiting != 3 || got.Stopped {
		t.Errorf("got other campaign %+v", got)
	}
	if got := claim(t, messages, delivery.Email); len(got) != 3 {
		t.Errorf("got %d emails of the other campaign, want 3", len(got))
	}
}

func TestACampaignIsStoppedBeforeItBegins(t *testing.T) {
	pool := newSegmentTestPool(t)
	id := approveFor(t, pool)
	execute(t, pool, `UPDATE messages SET next_attempt_at = now() + interval '1 day'`)
	stop(t, pool, id)
	cancelAll(t, NewMessages(pool))
	expectStates(t, pool, delivery.SMS, "Ada skipped campaign_stopped 0")
	expectCompleted(t, pool, id, true)

	// Without any messages, as if they were to be chosen later.
	withoutMessages := createCampaign(t, NewCampaigns(pool), everyone).ID
	execute(t, pool, `UPDATE campaigns SET approved_at = now() WHERE approved_at IS NULL`)
	stop(t, pool, withoutMessages)
	cancelAll(t, NewMessages(pool))
	expectCompleted(t, pool, withoutMessages, true)
}

func TestOnlyApprovedCampaignsCanBeStopped(t *testing.T) {
	campaigns := NewCampaigns(newSegmentTestPool(t))
	draft := createCampaign(t, campaigns, everyone)
	if _, err := campaigns.Stop(t.Context(), draft.ID, testUser); !errors.Is(err, campaign.ErrNotApproved) {
		t.Errorf("got error %v, want %v", err, campaign.ErrNotApproved)
	}
	if _, err := campaigns.Stop(t.Context(), unknownID, testUser); !errors.Is(err, campaign.ErrNotFound) {
		t.Errorf("got error %v, want %v", err, campaign.ErrNotFound)
	}
}
