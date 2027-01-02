package postgres

import (
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/segment"
)

func scheduleFor(t *testing.T, pool *pgxpool.Pool, at time.Time, conditions ...segment.Condition) string {
	t.Helper()
	campaigns := NewCampaigns(pool)
	draft := campaign.Draft{Rule: segment.Rule{Conditions: conditions}, Texts: everyone.Texts}
	id := createCampaign(t, campaigns, draft).ID
	approved, err := campaigns.Approve(t.Context(), id, testUser, campaign.Approval{Version: 1, GapsAccepted: true, ScheduledAt: &at})
	if err != nil || approved.ScheduledAt == nil || !approved.ScheduledAt.Equal(at.Truncate(time.Microsecond)) {
		t.Fatalf("got %+v, error %v", approved, err)
	}
	prepareAll(t, pool)
	return id
}

// begin moves the start of every scheduled campaign to this moment.
func begin(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	execute(t, pool, `UPDATE campaigns SET scheduled_at = now(); UPDATE messages SET next_attempt_at = now()`)
}

func expectDue(t *testing.T, messages *Messages, want bool) {
	t.Helper()
	if due, err := messages.HasDue(t.Context(), delivery.SMS); err != nil || due != want {
		t.Errorf("got due %t, error %v, want %t", due, err, want)
	}
}

func TestNothingIsSentBeforeTheScheduledTime(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	at := time.Now().Add(1500 * time.Millisecond)
	id := scheduleFor(t, pool, at)

	expectDue(t, messages, false)
	if early := claim(t, messages, delivery.SMS); len(early) != 0 {
		t.Fatalf("%d messages were taken too early", len(early))
	}
	if got := progressOf(t, pool, id); !reflect.DeepEqual(got, campaign.Progress{}) {
		t.Errorf("got %+v before the start, want nothing counted", got)
	}

	// Nobody does anything: the time alone makes the messages due.
	time.Sleep(time.Until(at) + 100*time.Millisecond)
	expectDue(t, messages, true)
	if got := progressOf(t, pool, id); !got.Started || got.SMS.Waiting != 1 {
		t.Errorf("got %+v after the start", got)
	}
	if got := claim(t, messages, delivery.SMS); len(got) != 1 {
		t.Errorf("got %d messages after the start, want 1", len(got))
	}
}

func TestConsentIsCheckedAtTheScheduledTime(t *testing.T) {
	pool := newSegmentTestPool(t)
	scheduleFor(t, pool, time.Now().Add(time.Hour))
	execute(t, pool, `
		UPDATE channel_consents SET granted = false
		WHERE channel = 'email' AND customer_id = (SELECT id FROM customers WHERE first_name = 'Ada')`)
	begin(t, pool)

	if got := claim(t, NewMessages(pool), delivery.Email); len(got) != 2 {
		t.Errorf("got %d messages, want 2", len(got))
	}
	expectStates(t, pool, delivery.Email, "Ada skipped no_consent 0", "Bora sending 0", "Derya sending 0")
}

func TestSimultaneousApprovalsForDifferentTimes(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	id := createCampaign(t, campaigns, everyone).ID

	const requests = 8
	errs := make([]error, requests)
	var group sync.WaitGroup
	for i := range requests {
		at := time.Now().Add(time.Duration(i+1) * time.Hour)
		group.Go(func() {
			_, errs[i] = campaigns.Approve(t.Context(), id, testUser, campaign.Approval{Version: 1, ScheduledAt: &at})
		})
	}
	group.Wait()

	accepted := 0
	for _, err := range errs {
		if err == nil {
			accepted++
		} else if !errors.Is(err, campaign.ErrOtherSchedule) {
			t.Errorf("got error %v, want %v", err, campaign.ErrOtherSchedule)
		}
	}
	if accepted != 1 {
		t.Errorf("%d approvals were accepted, want 1", accepted)
	}
}

func TestAScheduledCampaignIsCancelled(t *testing.T) {
	pool := newSegmentTestPool(t)
	id := scheduleFor(t, pool, time.Now().Add(time.Hour))
	stop(t, pool, id)
	cancelAll(t, NewMessages(pool))

	got := progressOf(t, pool, id)
	if got.Started || !got.Stopped || !got.Finished || got.SMS.Skipped != 1 || got.Email.Skipped != 3 {
		t.Errorf("got %+v", got)
	}
	// It has not begun, even when the time has passed since then.
	execute(t, pool, `UPDATE campaigns SET scheduled_at = now() - interval '1 hour', stopped_at = now() - interval '2 hours'`)
	if got := progressOf(t, pool, id); got.Started {
		t.Error("a cancelled campaign has started")
	}
	list, err := NewCampaigns(pool).List(t.Context(), 1)
	if err != nil || len(list) != 1 || list[0].Started || list[0].ScheduledAt == nil || list[0].Waiting != 0 {
		t.Errorf("got list %+v, error %v", list, err)
	}
}

// Without the right index, the queue would read every message of the future.
func TestMessagesOfTheFutureDoNotSlowTheQueueDown(t *testing.T) {
	const customers = 20_000
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, customers)
	id := scheduleFor(t, pool, time.Now().Add(time.Hour), fromRize)
	execute(t, pool, `VACUUM ANALYZE messages`)

	for name, query := range map[string]struct {
		sql  string
		args []any
	}{
		"due campaigns": {dueCampaigns, []any{delivery.SMS}},
		"claim":         {claimQuery, []any{delivery.SMS, id, 10, delivery.Lease}},
	} {
		if pages := countPages(t, pool, query.sql, query.args...); pages > 50 {
			t.Errorf("%s reads %d pages to find nothing", name, pages)
		}
	}
}

func countPages(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var encoded []byte
	err := inQueueOrder(t.Context(), pool, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) `+query, args...).Scan(&encoded)
	})
	if err != nil {
		t.Fatal(err)
	}
	var plans []struct {
		Plan struct {
			Hit  int `json:"Shared Hit Blocks"`
			Read int `json:"Shared Read Blocks"`
		}
	}
	if err := json.Unmarshal(encoded, &plans); err != nil {
		t.Fatal(err)
	}
	return plans[0].Plan.Hit + plans[0].Plan.Read
}
