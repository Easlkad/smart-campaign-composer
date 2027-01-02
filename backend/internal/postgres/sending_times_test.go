package postgres

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
)

func TestWhenSendingStartedAndFinished(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 3)
	campaigns, messages := NewCampaigns(pool), NewMessages(pool)
	read := func(id string) campaign.Campaign {
		got, err := campaigns.Get(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	expectNeither := func(when, id string) {
		if got := read(id); got.SendingStartedAt != nil || got.SendingFinishedAt != nil {
			t.Errorf("%s: got %v and %v", when, got.SendingStartedAt, got.SendingFinishedAt)
		}
	}

	draft := createCampaign(t, campaigns, everyone)
	expectNeither("a draft", draft.ID)
	later := time.Now().Add(time.Hour)
	if _, err := campaigns.Approve(t.Context(), draft.ID, testUser, campaign.Approval{Version: 1, ScheduledAt: &later}); err != nil {
		t.Fatal(err)
	}
	prepareAll(t, pool)
	expectNeither("before its time", draft.ID)
	stop(t, pool, draft.ID)
	for cancelOnce(t, messages) > 0 {
	}
	countFinished(t, pool)
	expectNeither("cancelled", draft.ID)

	id := approveFor(t, pool, fromRize)
	if got := read(id); got.SendingStartedAt == nil || !got.SendingStartedAt.Equal(*got.ApprovedAt) || got.SendingFinishedAt != nil {
		t.Errorf("while it is sent: got %v and %v", got.SendingStartedAt, got.SendingFinishedAt)
	}
	execute(t, pool, "UPDATE campaigns SET scheduled_at = approved_at - interval '1 minute' WHERE id = '"+id+"'")
	sendAll(t, messages)
	countFinished(t, pool)
	var last time.Time
	if err := pool.QueryRow(t.Context(), "SELECT max(finished_at) FROM messages WHERE campaign_id = $1", id).Scan(&last); err != nil {
		t.Fatal(err)
	}
	expectFinished := func(when string) {
		got := read(id)
		if !got.SendingStartedAt.Equal(*got.ScheduledAt) || got.SendingFinishedAt == nil || !got.SendingFinishedAt.Equal(last) {
			t.Errorf("%s: got %v and %v, want the end at %v", when, got.SendingStartedAt, got.SendingFinishedAt, last)
		}
	}
	expectFinished("finished")

	// Campaigns that were finished before this was kept.
	migrator := newTestMigrator(t)
	if _, err := migrator.DownTo(t.Context(), 26); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	pool.Reset()
	expectFinished("after the migration")
}

func TestTheLastProgressTellsWhoStoppedAndWhenItEnded(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 3)
	campaigns, messages := NewCampaigns(pool), NewMessages(pool)
	expect := func(when, id string, finished, stopped, hasEnd bool) {
		t.Helper()
		got := progressOf(t, pool, id)
		saved, err := campaigns.Get(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if got.Finished != finished || got.Stopped != stopped || (got.StoppedAt != nil) != stopped || (got.StoppedBy != nil) != stopped || (got.FinishedAt != nil) != hasEnd {
			t.Errorf("%s: got %+v", when, got)
		}
		if stopped && (!got.StoppedAt.Equal(*saved.StoppedAt) || got.StoppedBy.Username != "tester") {
			t.Errorf("%s: stopped at %v by %v", when, got.StoppedAt, got.StoppedBy)
		}
		if hasEnd && saved.SendingFinishedAt != nil && !got.FinishedAt.Equal(*saved.SendingFinishedAt) {
			t.Errorf("%s: ended at %v, the campaign says %v", when, got.FinishedAt, saved.SendingFinishedAt)
		}
	}
	cancelAll := func() {
		for cancelOnce(t, messages) > 0 {
		}
	}

	sent := approveFor(t, pool, fromRize)
	expect("before the first message", sent, false, false, false)
	claimed := claim(t, messages, delivery.SMS)
	finish(t, messages, claimed[0], delivery.Result{Status: delivery.Sent})
	expect("after the first message", sent, false, false, false)
	for _, message := range claimed[1:] {
		finish(t, messages, message, delivery.Result{Status: delivery.Sent})
	}
	sendAll(t, messages)
	expect("sent, before a worker has counted", sent, true, false, true)
	countFinished(t, pool)
	expect("sent and counted", sent, true, false, true)

	stopped := approveFor(t, pool, fromRize)
	stop(t, pool, stopped)
	expect("stopped, with open messages", stopped, false, true, false)
	cancelAll()
	expect("stopped and closed", stopped, true, true, true)
	countFinished(t, pool)
	expect("stopped and counted", stopped, true, true, true)

	planned := scheduleFor(t, pool, time.Now().Add(time.Hour))
	stop(t, pool, planned)
	cancelAll()
	expect("cancelled before its time", planned, true, true, false)
}

// beforeCount does something between the phase and the count of Progress.
type beforeCount struct{ do func() }

func (b *beforeCount) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if do := b.do; do != nil && strings.Contains(data.SQL, "GROUP BY channel, variant, status, reason") {
		b.do = nil
		do()
	}
	return ctx
}

func (*beforeCount) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestAStopDuringTheLastCountIsNotMissed(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 3)
	id := approveFor(t, pool, fromRize)
	config := pool.Config()
	config.ConnConfig.Tracer = &beforeCount{do: func() {
		stop(t, pool, id)
		for cancelOnce(t, NewMessages(pool)) > 0 {
		}
	}}
	traced, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer traced.Close()

	got, err := NewCampaigns(traced).Progress(t.Context(), id)
	if err != nil || !got.Finished || !got.Stopped || got.StoppedAt == nil || got.StoppedBy == nil || got.FinishedAt == nil {
		t.Errorf("got %+v, error %v", got, err)
	}
}
