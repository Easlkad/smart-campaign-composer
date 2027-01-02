package postgres

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/report"
)

// countOutcomesNow does not wait for the next round.
func countOutcomesNow(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	execute(t, pool, `UPDATE outcome_rounds SET due_at = now()`)
	counted, err := NewMessages(pool).CountOutcomes(t.Context())
	if err != nil {
		t.Fatalf("count outcomes: %v", err)
	}
	return counted
}

// savedOutcomes lists "channel outcome reason count" of all campaigns.
func savedOutcomes(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `
		SELECT concat_ws(' ', channel, outcome, nullif(reason, ''), sum(count)) FROM campaign_outcomes
		GROUP BY channel, outcome, reason ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	outcomes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return outcomes
}

func expectOutcomes(t *testing.T, pool *pgxpool.Pool, when string, want ...string) {
	t.Helper()
	if got := savedOutcomes(t, pool); !slices.Equal(got, want) {
		t.Errorf("%s: got %q, want %q", when, got, want)
	}
}

func waitingOf(t *testing.T, pool *pgxpool.Pool, id string) [2]int {
	t.Helper()
	var waiting [2]int
	const query = `SELECT waiting_sms, waiting_email FROM campaign_counts WHERE campaign_id = $1`
	if err := pool.QueryRow(t.Context(), query, id).Scan(&waiting[0], &waiting[1]); err != nil {
		t.Fatal(err)
	}
	return waiting
}

func openCampaignOf(t *testing.T, id string, finished bool) openCampaign {
	t.Helper()
	open := openCampaign{Finished: finished}
	if err := open.ID.Scan(id); err != nil {
		t.Fatal(err)
	}
	return open
}

func TestOutcomesFollowTheCampaign(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 5)
	messages := NewMessages(pool)
	id := approveOnly(t, pool)
	if countOutcomesNow(t, pool) != 1 || waitingOf(t, pool, id) != [2]int{5, 0} {
		t.Errorf("before the preparation: waiting %v", waitingOf(t, pool, id))
	}
	expectOutcomes(t, pool, "before the preparation")

	prepareAll(t, pool)
	sending := claim(t, messages, delivery.SMS)
	finish(t, messages, sending[0], delivery.Result{Status: delivery.Sent})
	finish(t, messages, sending[1], delivery.Result{Status: delivery.Failed, Reason: delivery.ReasonRejected})
	finish(t, messages, sending[2], delivery.Result{Status: delivery.Pending, Reason: delivery.ReasonThrottled})
	countOutcomesNow(t, pool)
	expectOutcomes(t, pool, "while it runs", "sms failed rejected 1", "sms sent 1")
	if got := waitingOf(t, pool, id); got != [2]int{3, 0} {
		t.Errorf("waiting %v", got)
	}

	stop(t, pool, id)
	cancelAll(t, messages)
	finish(t, messages, sending[3], delivery.Result{Status: delivery.Sent})
	finish(t, messages, sending[4], delivery.Result{Status: delivery.Unknown, Reason: delivery.ReasonNoAnswer})
	countFinished(t, pool)
	countOutcomesNow(t, pool)
	final := []string{"sms cancelled campaign_stopped 1", "sms failed rejected 1", "sms sent 2", "sms unknown no_answer 1"}
	expectOutcomes(t, pool, "after the stop", final...)
	if counted := countOutcomesNow(t, pool); counted != 0 {
		t.Errorf("a finished campaign was counted again: %d", counted)
	}

	finish(t, messages, sending[4], delivery.Result{Status: delivery.Sent})
	expectOutcomes(t, pool, "until the next count", final...)
	countFinished(t, pool)
	countOutcomesNow(t, pool)
	expectOutcomes(t, pool, "after the late result", "sms cancelled campaign_stopped 1", "sms failed rejected 1", "sms sent 3")
}

func TestOnlyCampaignsThatHaveBegunAreCounted(t *testing.T) {
	pool := newSegmentTestPool(t)
	createCampaign(t, NewCampaigns(pool), everyone)
	id := scheduleFor(t, pool, time.Now().Add(time.Hour))
	prepareAll(t, pool)
	if counted := countOutcomesNow(t, pool); counted != 0 {
		t.Errorf("counted %d campaigns before the start", counted)
	}
	stop(t, pool, id)
	cancelAll(t, NewMessages(pool))
	countOutcomesNow(t, pool)
	if got := savedOutcomes(t, pool); len(got) != 2 {
		t.Errorf("cancelled before the start: got %q", got)
	}
}

func TestPeopleWhoWereSetAsideHaveFailed(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 5)
	id := approveOnly(t, pool)
	execute(t, pool, `UPDATE recipient_parts SET set_aside_at = '2026-12-31T21:00:00Z'`)
	countOutcomesNow(t, pool)
	expectOutcomes(t, pool, "set aside", "sms failed not_prepared 5")
	if got := waitingOf(t, pool, id); got != [2]int{} {
		t.Errorf("waiting %v", got)
	}
	var day string
	if err := pool.QueryRow(t.Context(), `SELECT day::text FROM campaign_outcomes`).Scan(&day); err != nil || day != "2027-01-01" {
		t.Errorf("got day %s, error %v", day, err)
	}
}

func TestWorkersTakeTurnsToCount(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	approveFor(t, pool)
	var mutex sync.Mutex
	var workers sync.WaitGroup
	total := 0
	for range 5 {
		workers.Go(func() {
			counted, err := messages.CountOutcomes(t.Context())
			if err != nil {
				t.Error(err)
			}
			mutex.Lock()
			defer mutex.Unlock()
			total += counted
		})
	}
	workers.Wait()
	if total != 1 {
		t.Errorf("counted %d times in one round", total)
	}
	if again, err := messages.CountOutcomes(t.Context()); err != nil || again != 0 {
		t.Errorf("counted %d again before the next round, error %v", again, err)
	}
	var pause time.Duration
	if err := pool.QueryRow(t.Context(), `SELECT due_at - now() FROM outcome_rounds`).Scan(&pause); err != nil {
		t.Fatal(err)
	}
	if pause < outcomeInterval/2 || pause > outcomeInterval {
		t.Errorf("the next round is in %s", pause)
	}
}

// Thousands of campaigns from before an update must not hold up the running ones.
func TestFinishedCampaignsWaitForTheRunningOnes(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	approveFor(t, pool)
	sendAll(t, messages)
	countFinished(t, pool)
	running := approveFor(t, pool)
	if counted, err := messages.countOpenCampaigns(t.Context(), time.Now()); err != nil || counted != 1 {
		t.Errorf("counted %d campaigns, error %v", counted, err)
	}
	waitingOf(t, pool, running)
}

func TestTwoCountsOfOneCampaign(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	id := approveFor(t, pool)
	finish(t, messages, claim(t, messages, delivery.SMS)[0], delivery.Result{Status: delivery.Sent})
	for _, finished := range []bool{false, true} {
		if finished {
			sendAll(t, messages)
			execute(t, pool, `UPDATE messages SET status = 'sent', finished_at = now() WHERE status = 'sending'`)
			countFinished(t, pool)
		}
		var counts sync.WaitGroup
		for range 8 {
			counts.Go(func() {
				if err := messages.saveOutcomes(t.Context(), openCampaignOf(t, id, finished)); err != nil && !isTakenBySomebody(err) {
					t.Error(err)
				}
			})
		}
		counts.Wait()
	}
	var saved, sent int
	const query = `SELECT (SELECT sum(count) FROM campaign_outcomes), (SELECT count(*) FROM messages WHERE status = 'sent')`
	if err := pool.QueryRow(t.Context(), query).Scan(&saved, &sent); err != nil || saved != sent {
		t.Errorf("saved %d of %d, error %v", saved, sent, err)
	}
}

// A slow worker began to count while the campaign was running. Nobody would
// correct its old numbers when they replaced the final ones.
func TestAnOldCountDoesNotReplaceTheFinalOutcomes(t *testing.T) {
	pool := newSegmentTestPool(t)
	id := approveFor(t, pool)
	countOutcomesNow(t, pool)

	final, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer final.Rollback(t.Context())
	if _, err := final.Exec(t.Context(), `UPDATE campaign_counts SET counted_at = now(), waiting_sms = 0, waiting_email = 0`); err != nil {
		t.Fatal(err)
	}
	slow := make(chan error, 1)
	go func() { slow <- NewMessages(pool).saveOutcomes(t.Context(), openCampaignOf(t, id, false)) }()
	waitForLock(t, pool)
	if err := final.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-slow; !isTakenBySomebody(err) {
		t.Errorf("the slow count ended with %v", err)
	}
	if got := waitingOf(t, pool, id); got != [2]int{} {
		t.Errorf("waiting %v", got)
	}
}

// The result arrives after the messages were read, but before they are saved.
func TestALateResultDuringTheCountOfOutcomes(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	id := approveFor(t, pool)
	late := loseAWorker(t, pool)
	countFinished(t, pool)

	// Somebody else's lock holds up the count just before it saves.
	execute(t, pool, `INSERT INTO campaign_counts VALUES ('`+id+`', now(), 0, 0)`)
	blocker, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(t.Context())
	if _, err := blocker.Exec(t.Context(), `SELECT FROM campaign_counts FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	counted, finished := make(chan error, 1), make(chan error, 1)
	go func() { counted <- messages.saveOutcomes(t.Context(), openCampaignOf(t, id, true)) }()
	waitForLock(t, pool)
	go func() { finished <- messages.Finish(t.Context(), late, delivery.Result{Status: delivery.Sent}) }()
	select {
	case err := <-finished:
		t.Fatalf("the late result did not wait, error %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := blocker.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-counted; err != nil {
		t.Fatal(err)
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	countFinished(t, pool)
	countOutcomesNow(t, pool)
	for _, outcome := range savedOutcomes(t, pool) {
		if outcome == "sms unknown worker_lost 1" {
			t.Error("the late result is missing")
		}
	}
}

func reportDay(text string) time.Time {
	day, err := time.Parse(time.DateOnly, text)
	if err != nil {
		panic(err)
	}
	return day
}

// addReported makes a finished campaign with outcomes like "2027-01-01 sms sent 5".
func addReported(t *testing.T, pool *pgxpool.Pool, outcomes ...string) string {
	t.Helper()
	id := createCampaign(t, NewCampaigns(pool), everyone).ID
	execute(t, pool, `UPDATE campaigns SET approved_at = now(), final_messages = 1, final_sent = 1, outcomes_final = true WHERE id = '`+id+`'`)
	for _, line := range outcomes {
		var day, channel, outcome string
		var count int
		if _, err := fmt.Sscan(line, &day, &channel, &outcome, &count); err != nil {
			t.Fatal(err)
		}
		execute(t, pool, fmt.Sprintf(`INSERT INTO campaign_outcomes VALUES ('%s', '%s', '%s', '%s', 'x', %d)`, id, day, channel, outcome, count))
	}
	return id
}

func TestReportOfAPeriod(t *testing.T) {
	pool := newSegmentTestPool(t)
	reports := NewReports(pool)
	addReported(t, pool, "2026-12-30 sms sent 100", "2026-12-29 sms sent 1000")
	both := addReported(t, pool, "2026-12-31 sms sent 10", "2027-01-01 sms sent 1", "2027-01-01 email failed 2")
	late := addReported(t, pool, "2027-01-02 email sent 3", "2027-01-03 email sent 4000")
	period := report.Period{From: reportDay("2027-01-01"), To: reportDay("2027-01-02")}

	summary, err := reports.Summary(t.Context(), period)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%+v %+v", summary.Totals, summary.Previous); got !=
		"{Campaigns:2 Channels:{SMS:{Sent:1 Cancelled:0 Failed:0 Skipped:0 Unknown:0} Email:{Sent:3 Cancelled:0 Failed:2 Skipped:0 Unknown:0}}} "+
			"{Campaigns:2 Channels:{SMS:{Sent:110 Cancelled:0 Failed:0 Skipped:0 Unknown:0} Email:{Sent:0 Cancelled:0 Failed:0 Skipped:0 Unknown:0}}}" {
		t.Errorf("got %s", got)
	}
	page, err := reports.Campaigns(t.Context(), period, nil)
	if err != nil || len(page.Campaigns) != 2 || page.Previous != nil || page.Next != nil {
		t.Fatalf("got %+v, error %v", page, err)
	}
	first, second := page.Campaigns[0], page.Campaigns[1]
	if first.ID != late || first.LastDay != "2027-01-02" || first.Email.Sent != 3 || first.State != campaign.StateFinished || first.Brief == "" {
		t.Errorf("got %+v", first)
	}
	if second.ID != both || second.LastDay != "2027-01-01" || second.SMS.Sent != 1 || second.Email.Failed != 2 {
		t.Errorf("got %+v", second)
	}
}

func TestPagesOfReportedCampaigns(t *testing.T) {
	pool := newSegmentTestPool(t)
	reports := NewReports(pool)
	var all []string
	for range reportPageLength + 2 {
		all = append(all, addReported(t, pool, "2099-01-01 sms sent 1"))
		addReported(t, pool, "2098-12-31 sms sent 1")
		addReported(t, pool, "2099-01-02 sms sent 1")
	}
	slices.Reverse(all)
	period := report.Period{From: reportDay("2099-01-01"), To: reportDay("2099-01-01")}
	read := func(cursor *campaign.Cursor, want []string) report.Page {
		t.Helper()
		page, err := reports.Campaigns(t.Context(), period, cursor)
		var ids []string
		for _, line := range page.Campaigns {
			ids = append(ids, line.ID)
		}
		if err != nil || !slices.Equal(ids, want) {
			t.Errorf("got %v, want %v, error %v", ids, want, err)
		}
		return page
	}
	first := read(nil, all[:reportPageLength])
	last := read(first.Next, all[reportPageLength:])
	if first.Previous != nil || last.Next != nil {
		t.Error("there is nothing beyond the ends")
	}
	read(last.Previous, all[:reportPageLength])

	// Campaigns made after the period cannot be in it.
	period = report.Period{From: reportDay("2020-01-01"), To: reportDay("2020-01-01")}
	if page := read(nil, nil); page.Campaigns == nil {
		t.Error("no campaigns are an empty list")
	}
}

func TestFreshnessOfAReport(t *testing.T) {
	pool := newSegmentTestPool(t)
	messages := NewMessages(pool)
	period := report.Period{From: reportDay("2027-01-01"), To: reportDay("2027-01-01")}
	check := func(when string, uncounted int, counted bool) {
		t.Helper()
		summary, err := NewReports(pool).Summary(t.Context(), period)
		if err != nil {
			t.Fatal(err)
		}
		if summary.Uncounted != uncounted || (time.Since(summary.AsOf) > time.Hour) != counted {
			t.Errorf("%s: %d uncounted, as of %s", when, summary.Uncounted, summary.AsOf)
		}
	}
	check("no campaigns", 0, false)
	scheduleFor(t, pool, time.Now().Add(time.Hour))
	check("only a scheduled campaign", 0, false)
	approveFor(t, pool)
	check("just begun", 1, false)
	countOutcomesNow(t, pool)
	execute(t, pool, `UPDATE campaign_counts SET counted_at = now() - interval '2 hours'`)
	check("counted two hours ago", 0, true)
	sendAll(t, messages)
	countFinished(t, pool)
	check("finished, with old numbers", 0, true)
	countOutcomesNow(t, pool)
	execute(t, pool, `UPDATE campaign_counts SET counted_at = now() - interval '2 hours'`)
	check("with final numbers", 0, false)
}

func TestCurrentCampaigns(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	sending := approveFor(t, pool)
	stopping := approveFor(t, pool)
	claim(t, NewMessages(pool), delivery.SMS)
	stop(t, pool, stopping)
	createCampaign(t, campaigns, everyone)
	later := scheduleFor(t, pool, time.Now().Add(2*time.Hour))
	sooner := scheduleFor(t, pool, time.Now().Add(time.Hour))
	stop(t, pool, scheduleFor(t, pool, time.Now().Add(time.Hour)))
	var waiting []string
	for range 60 {
		id := createCampaign(t, campaigns, everyone).ID
		if _, err := campaigns.RequestApproval(t.Context(), id, testUser, 1); err != nil {
			t.Fatal(err)
		}
		waiting = append(waiting, id)
	}

	current, err := NewReports(pool).Current(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for name, group := range map[string]struct {
		got   report.Group
		total int
		want  []string
		state campaign.State
	}{
		"sending":   {current.Sending, 2, []string{stopping, sending}, campaign.StateStopping},
		"awaiting":  {current.Awaiting, 60, waiting[:reportLines], campaign.StateRequested},
		"scheduled": {current.Scheduled, 2, []string{sooner, later}, campaign.StateScheduled},
	} {
		var ids []string
		for _, line := range group.got.Campaigns {
			ids = append(ids, line.ID)
			times := []*time.Time{line.ApprovedAt, line.RequestedAt, line.ScheduledAt}
			if got := slices.IndexFunc(times, func(at *time.Time) bool { return at != nil }); got != slices.Index([]string{"sending", "awaiting", "scheduled"}, name) {
				t.Errorf("%s: wrong times %v", name, times)
			}
		}
		if group.got.Total != group.total || !slices.Equal(ids, group.want) || group.got.Campaigns[0].State != group.state {
			t.Errorf("%s: got %+v, want %d and %v", name, group.got, group.total, group.want)
		}
	}
}
