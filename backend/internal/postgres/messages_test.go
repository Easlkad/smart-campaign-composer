package postgres

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/segment"
)

// approveFor queues a campaign for the customers of the segment fixture and
// returns its ID.
func approveFor(t *testing.T, pool *pgxpool.Pool, conditions ...segment.Condition) string {
	t.Helper()
	draft := campaign.Draft{Rule: segment.Rule{Conditions: conditions}, Texts: everyone.Texts}
	campaigns := NewCampaigns(pool)
	id := createCampaign(t, campaigns, draft).ID
	if _, err := campaigns.Approve(t.Context(), id, testUser, campaign.Approval{Version: 1, GapsAccepted: true}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	prepareAll(t, pool)
	return id
}

func claim(t *testing.T, messages *Messages, channel delivery.Channel) []delivery.Message {
	t.Helper()
	claimed, err := messages.Claim(t.Context(), channel, 100)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	return claimed.Messages
}

func finish(t *testing.T, messages *Messages, message delivery.Message, result delivery.Result) {
	t.Helper()
	if err := messages.Finish(t.Context(), message, result); err != nil {
		t.Fatalf("finish: %v", err)
	}
}

func execute(t *testing.T, pool *pgxpool.Pool, query string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), query); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// messageStates lists "name status reason attempts" of one channel.
func messageStates(t *testing.T, pool *pgxpool.Pool, channel delivery.Channel) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `
		SELECT concat_ws(' ', c.first_name, m.status, m.reason, m.attempts)
		FROM messages m JOIN customers c ON c.id = m.customer_id
		WHERE m.channel = $1 ORDER BY c.first_name`, channel)
	if err != nil {
		t.Fatal(err)
	}
	states, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return states
}

func expectStates(t *testing.T, pool *pgxpool.Pool, channel delivery.Channel, want ...string) {
	t.Helper()
	if got := messageStates(t, pool, channel); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestClaimedMessageHasEverythingToSendIt(t *testing.T) {
	pool := newSegmentTestPool(t)
	approveFor(t, pool)

	got := claim(t, NewMessages(pool), delivery.SMS)
	if len(got) != 1 {
		t.Fatalf("got %d messages, want 1", len(got))
	}
	if got[0].To != "1" || got[0].Recipient.FirstName != "Ada" || got[0].Content != turkishText.Content || got[0].Claims != 1 {
		t.Errorf("got %+v", got[0])
	}
	if again := claim(t, NewMessages(pool), delivery.SMS); len(again) != 0 {
		t.Errorf("the message was taken twice: %+v", again)
	}
}

func TestTwoWorkersNeverTakeTheSameMessage(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 200)
	approveFor(t, pool, fromRize)
	messages := NewMessages(pool)

	var mutex sync.Mutex
	taken := map[string]int{}
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			for {
				claimed, err := messages.Claim(t.Context(), delivery.SMS, 7)
				if err != nil {
					t.Error(err)
				}
				if len(claimed.Messages) == 0 {
					return
				}
				mutex.Lock()
				for _, message := range claimed.Messages {
					taken[message.ID]++
				}
				mutex.Unlock()
			}
		})
	}
	workers.Wait()
	if len(taken) != 200 {
		t.Errorf("got %d different messages, want 200", len(taken))
	}
	for id, count := range taken {
		if count != 1 {
			t.Errorf("message %s was taken %d times", id, count)
		}
	}
}

func TestCustomersAreCheckedAgainBeforeSending(t *testing.T) {
	pool := newSegmentTestPool(t)
	approveFor(t, pool, segment.Orders{Count: segment.AtMost(1), WithinDays: 30})
	execute(t, pool, `
		UPDATE channel_consents SET granted = false
		WHERE channel = 'email' AND customer_id = (SELECT id FROM customers WHERE first_name = 'Ada');
		WITH bought AS (
			INSERT INTO orders (customer_id) SELECT id FROM customers WHERE first_name = 'Bora' RETURNING id
		)
		INSERT INTO order_items (order_id, product_id, quantity, unit_price_kurus)
		SELECT bought.id, products.id, 1, 100 FROM bought, products WHERE products.name = 'Bot'`)

	got := claim(t, NewMessages(pool), delivery.Email)
	if len(got) != 1 || got[0].Recipient.FirstName != "Derya" {
		t.Errorf("got %+v, want only Derya", got)
	}
	expectStates(t, pool, delivery.Email, "Ada skipped no_consent 0", "Bora skipped left_segment 0", "Derya sending 0")
}

func TestFinishedMessages(t *testing.T) {
	pool := newSegmentTestPool(t)
	approveFor(t, pool)
	messages := NewMessages(pool)

	first := claim(t, messages, delivery.SMS)[0]
	finish(t, messages, first, delivery.Result{
		Status: delivery.Pending, Reason: delivery.ReasonUnavailable, UsedAttempt: true, RetryIn: time.Hour,
	})
	expectStates(t, pool, delivery.SMS, "Ada pending unavailable 1")
	if early := claim(t, messages, delivery.SMS); len(early) != 0 {
		t.Errorf("the message was taken before its pause was over")
	}

	execute(t, pool, `UPDATE messages SET next_attempt_at = now()`)
	second := claim(t, messages, delivery.SMS)[0]
	if second.Claims != 2 || second.Attempts != 1 {
		t.Errorf("got claim %d and %d attempts, want 2 and 1", second.Claims, second.Attempts)
	}
	finish(t, messages, first, delivery.Result{Status: delivery.Failed, Reason: "late"})
	expectStates(t, pool, delivery.SMS, "Ada sending unavailable 1")
	finish(t, messages, second, delivery.Result{Status: delivery.Sent})
	expectStates(t, pool, delivery.SMS, "Ada sent 1")
}

func TestARetryDoesNotWaitBehindTheWholeCampaign(t *testing.T) {
	pool := newSegmentTestPool(t)
	approveFor(t, pool)
	messages := NewMessages(pool)
	claimOne := func() delivery.Message {
		t.Helper()
		batch, err := messages.Claim(t.Context(), delivery.Email, 1)
		if err != nil || len(batch.Messages) != 1 {
			t.Fatalf("got %+v, error %v", batch, err)
		}
		return batch.Messages[0]
	}

	first := claimOne()
	finish(t, messages, first, delivery.Result{Status: delivery.Pending, RetryIn: time.Hour})
	if next := claimOne(); next.ID == first.ID {
		t.Error("the message was taken before its pause was over")
	}
	// Due for a moment only, while the others are due since the approval.
	execute(t, pool, `UPDATE messages SET next_attempt_at = now() WHERE claims = 1 AND status = 'pending'`)
	if next := claimOne(); next.ID != first.ID {
		t.Error("the retry was not taken first")
	}
}

func TestHasDue(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	expect := func(when string, want bool) {
		t.Helper()
		if due, err := messages.HasDue(t.Context(), delivery.SMS); err != nil || due != want {
			t.Errorf("%s: got %t, error %v, want %t", when, due, err, want)
		}
	}

	expect("without messages", false)
	approveFor(t, pool)
	expect("after the approval", true)
	message := claim(t, messages, delivery.SMS)[0]
	expect("while the message is being sent", false)
	finish(t, messages, message, delivery.Result{Status: delivery.Pending, RetryIn: time.Hour})
	expect("during the pause of a retry", false)
}

func TestRecoverMessagesOfALostWorker(t *testing.T) {
	for name, tt := range map[string]struct {
		sendAgain   bool
		want        string
		wantClaimed int
	}{
		"sending again is safe":     {true, "Ada pending worker_lost 1", 1},
		"sending again is not safe": {false, "Ada unknown worker_lost 1", 0},
	} {
		t.Run(name, func(t *testing.T) {
			pool := newSegmentTestPool(t)
			approveFor(t, pool)
			messages := NewMessages(pool)
			claim(t, messages, delivery.SMS)

			if recovered, err := messages.Recover(t.Context(), tt.sendAgain); err != nil || recovered != 0 {
				t.Errorf("recovered %d messages of a living worker, error %v", recovered, err)
			}
			execute(t, pool, `UPDATE messages SET lease_until = now() - interval '1 second' WHERE status = 'sending'`)
			if recovered, err := messages.Recover(t.Context(), tt.sendAgain); err != nil || recovered != 1 {
				t.Errorf("recovered %d messages, error %v, want 1", recovered, err)
			}
			expectStates(t, pool, delivery.SMS, tt.want)
			if got := claim(t, messages, delivery.SMS); len(got) != tt.wantClaimed {
				t.Errorf("got %d messages to send, want %d", len(got), tt.wantClaimed)
			}
		})
	}
}

func TestBacklog(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	approveFor(t, pool)
	execute(t, pool, `UPDATE messages SET next_attempt_at = now() - interval '90 seconds' WHERE channel = 'email'`)
	claim(t, messages, delivery.SMS)
	scheduleFor(t, pool, time.Now().Add(time.Hour))

	got, err := messages.Backlog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got[delivery.SMS] != (delivery.Backlog{Later: 1}) {
		t.Errorf("got %+v, want only the scheduled message", got[delivery.SMS])
	}
	email := got[delivery.Email]
	if email.Due != 3 || email.Later != 3 || (email.Delay-90*time.Second).Abs() > 10*time.Second {
		t.Errorf("got %+v, want 3 due and 3 later messages and 90 seconds", email)
	}
}

// A delayed message has not left the worker. It goes through all checks again.
func TestADelayedMessageIsCheckedAgain(t *testing.T) {
	delayed := delivery.Result{Status: delivery.Pending, Reason: delivery.ReasonDelayed}
	for _, tt := range []struct {
		name      string
		meanwhile func(t *testing.T, pool *pgxpool.Pool, campaignID string)
		want      string
	}{
		{"nothing changed", func(*testing.T, *pgxpool.Pool, string) {}, "Ada sending delayed 0"},
		{"consent withdrawn", func(t *testing.T, pool *pgxpool.Pool, _ string) {
			execute(t, pool, `UPDATE channel_consents SET granted = false`)
		}, "Ada skipped no_consent 0"},
		{"customer deleted", func(t *testing.T, pool *pgxpool.Pool, _ string) {
			deleteCustomer(t, pool, `first_name = 'Ada'`)
		}, " skipped customer_deleted 0"},
		{"campaign stopped", func(t *testing.T, pool *pgxpool.Pool, id string) { stop(t, pool, id) }, "Ada skipped campaign_stopped 0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool := newSegmentTestPool(t)
			messages := NewMessages(pool)
			id := approveFor(t, pool)
			first := claim(t, messages, delivery.SMS)[0]
			tt.meanwhile(t, pool, id)
			finish(t, messages, first, delayed)
			claim(t, messages, delivery.SMS)
			expectStates(t, pool, delivery.SMS, tt.want)
		})
	}
}

// A frozen worker wakes up after its lease. Its message was not sent, so the
// result must not disturb whoever has it now.
func TestADelayedMessageAfterTheLease(t *testing.T) {
	delayed := delivery.Result{Status: delivery.Pending, Reason: delivery.ReasonDelayed}
	for _, tt := range []struct {
		name      string
		sendAgain bool
		takenOver bool
		want      string
	}{
		{"another worker has it", true, true, "Ada sending worker_lost 1"},
		{"it counted as unknown", false, false, "Ada pending worker_lost 1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool := newSegmentTestPool(t)
			messages := NewMessages(pool)
			approveFor(t, pool)
			first := claim(t, messages, delivery.SMS)[0]
			execute(t, pool, `UPDATE messages SET lease_until = now() - interval '1 second' WHERE status = 'sending'`)
			if _, err := messages.Recover(t.Context(), tt.sendAgain); err != nil {
				t.Fatal(err)
			}
			if tt.takenOver {
				claim(t, messages, delivery.SMS)
			}
			finish(t, messages, first, delayed)
			expectStates(t, pool, delivery.SMS, tt.want)
		})
	}
}
