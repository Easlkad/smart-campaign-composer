package postgres

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

const otherUser account.UserID = "00000000-0000-7000-8000-0000000000bb"

const beforeHistory = 25

func addOtherUser(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	execute(t, pool, `INSERT INTO users (id, username, name, role, password_hash) VALUES ('`+string(otherUser)+`', 'other', 'Otto Other', 'marketer', '')`)
}

// saying is the Turkish text with another SMS.
func saying(sms string) campaign.Draft {
	text := turkishText
	text.SMS = sms
	return campaign.Draft{Rule: everyone.Rule, Texts: []campaign.Text{text}}
}

func edit(t *testing.T, campaigns *Campaigns, by account.UserID, before campaign.Campaign, draft campaign.Draft, restoredFrom int) campaign.Campaign {
	t.Helper()
	after := campaign.Snapshot{Draft: draft, Unsupported: before.Unsupported}
	updated, err := campaigns.Update(t.Context(), before.ID, by, campaign.Edit{Before: before, After: after, RestoredFrom: restoredFrom, KnownRequest: requestOf(t, campaigns, before.ID)})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	return updated
}

// requestOf is what somebody sees who has just loaded the campaign.
func requestOf(t *testing.T, campaigns *Campaigns, id string) campaign.KnownRequest {
	t.Helper()
	current, err := campaigns.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return campaign.KnownRequest{At: current.RequestedAt}
}

func readHistory(t *testing.T, pool *pgxpool.Pool, id string, request campaign.HistoryRequest, pageLength int) campaign.History {
	t.Helper()
	history, err := NewCampaigns(pool).History(t.Context(), id, request, pageLength)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	return history
}

// storyOf writes the events from the oldest to the newest, as "number kind
// version by saves details".
func storyOf(history campaign.History) []string {
	var story []string
	for _, event := range slices.Backward(history.Events) {
		by := "-"
		if event.By != nil {
			by = event.By.Username
		}
		line := fmt.Sprintf("%d %s v%d %s", event.Number, event.Kind, event.Version, by)
		if event.Saves > 1 {
			line += fmt.Sprintf(" x%d", event.Saves)
		}
		if details := string(event.Details); details != "{}" {
			line += " " + details
		}
		story = append(story, line)
	}
	return story
}

func expectStory(t *testing.T, history campaign.History, want ...string) {
	t.Helper()
	if got := storyOf(history); !slices.Equal(got, want) {
		t.Errorf("got the story\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// changeHistory does what only the owner of the database can do.
func changeHistory(t *testing.T, pool *pgxpool.Pool, statement string) {
	t.Helper()
	execute(t, pool, "ALTER TABLE campaign_events DISABLE TRIGGER USER; "+statement+"; ALTER TABLE campaign_events ENABLE TRIGGER USER")
}

func TestTheHistoryTellsWhoDidWhat(t *testing.T) {
	pool := newSegmentTestPool(t)
	addOtherUser(t, pool)
	campaigns := NewCampaigns(pool)
	first := createCampaign(t, campaigns, everyone)
	second := edit(t, campaigns, testUser, first, saying("bir"), 0)
	third := edit(t, campaigns, testUser, second, saying("iki"), 0)
	fourth := edit(t, campaigns, otherUser, third, saying("üç"), 0)
	for range 2 { // Asking again is no event.
		if _, err := campaigns.RequestApproval(t.Context(), first.ID, otherUser, 4); err != nil {
			t.Fatal(err)
		}
	}
	fifth := edit(t, campaigns, testUser, fourth, second.Draft, 2)
	if _, err := campaigns.RequestApproval(t.Context(), first.ID, testUser, 5); err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	approval := campaign.Approval{Version: 5, GapsAccepted: true, GroupsAccepted: true, FallbacksAccepted: []string{"en"}, ScheduledAt: &start}
	for range 2 {
		if _, err := campaigns.Approve(t.Context(), first.ID, testUser, approval); err != nil {
			t.Fatal(err)
		}
		if _, err := campaigns.Stop(t.Context(), first.ID, otherUser); err != nil {
			t.Fatal(err)
		}
	}

	history := readHistory(t, pool, first.ID, campaign.HistoryRequest{}, 25)
	expectStory(t, history,
		"1 created v1 tester",
		"3 edited v3 tester x2",
		"4 edited v4 other",
		"5 approval_requested v4 other",
		"6 request_ended v4 tester",
		`7 restored v5 tester {"from_version": 2}`,
		"8 approval_requested v5 tester",
		`9 approved v5 tester {"gaps_accepted": true, "groups_accepted": true, "everyone_accepted": false, "fallbacks_accepted": ["en"]}`,
		`10 scheduled v5 tester {"scheduled_at": "`+start.Format(time.RFC3339)+`"}`,
		"11 cancelled v5 other",
	)
	for i, event := range history.Events {
		if event.At.Before(event.BeganAt) || i > 0 && history.Events[i-1].BeganAt.Before(event.At) {
			t.Errorf("event %d is out of time", event.Number)
		}
	}

	// Every version is still there, as it was.
	for _, want := range []campaign.Campaign{first, second, third, fourth, fifth} {
		got, err := campaigns.Revision(t.Context(), first.ID, want.Version)
		if err != nil || !reflect.DeepEqual(got.Snapshot, want.Snapshot()) || got.By == nil {
			t.Errorf("version %d: got %+v, error %v, want %+v", want.Version, got, err, want.Snapshot())
		}
	}
	if _, err := campaigns.Revision(t.Context(), first.ID, 6); !errors.Is(err, campaign.ErrRevisionNotFound) {
		t.Errorf("a version that never was: got error %v", err)
	}
	for _, id := range []string{unknownID, "x"} {
		_, historyErr := campaigns.History(t.Context(), id, campaign.HistoryRequest{}, 25)
		_, revisionErr := campaigns.Revision(t.Context(), id, 1)
		if !errors.Is(historyErr, campaign.ErrNotFound) || !errors.Is(revisionErr, campaign.ErrNotFound) {
			t.Errorf("campaign %s: got errors %v and %v", id, historyErr, revisionErr)
		}
	}
}

// A request does not change the version, so the version alone cannot protect it.
func TestARestoreDoesNotEndARequestThatNobodyHasSeen(t *testing.T) {
	pool := newSegmentTestPool(t)
	addOtherUser(t, pool)
	campaigns := NewCampaigns(pool)
	first := createCampaign(t, campaigns, everyone)
	second := edit(t, campaigns, testUser, first, saying("iki"), 0)
	restore := func(known campaign.KnownRequest) (campaign.Campaign, error) {
		return campaigns.Update(t.Context(), first.ID, testUser, campaign.Edit{Before: second, After: first.Snapshot(), RestoredFrom: 1, KnownRequest: known})
	}

	// The request is made, but not committed, when the restore begins.
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	_, err = tx.Exec(t.Context(), "UPDATE campaigns SET approval_requested_at = now(), approval_requested_by = $2, approval_requested_version = version WHERE id = $1", first.ID, otherUser)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := restore(campaign.KnownRequest{})
		result <- err
	}()
	waitForLock(t, pool)
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, campaign.ErrRequestChanged) {
		t.Errorf("a request in the meantime: got error %v", err)
	}
	current, err := campaigns.Get(t.Context(), first.ID)
	if err != nil || current.Version != 2 || current.RequestedAt == nil || !reflect.DeepEqual(current.Snapshot(), second.Snapshot()) {
		t.Fatalf("the refused restore has changed %+v, error %v", current, err)
	}

	another := current.RequestedAt.Add(-time.Second)
	if _, err := restore(campaign.KnownRequest{At: &another}); !errors.Is(err, campaign.ErrRequestChanged) {
		t.Errorf("another request: got error %v", err)
	}
	restored, err := restore(campaign.KnownRequest{At: current.RequestedAt})
	if err != nil || restored.Version != 3 || restored.RequestedAt != nil {
		t.Errorf("the request that was seen: got %+v, error %v", restored, err)
	}
	// The request of version 2 is over, so there is none to know about.
	if _, err := restore(campaign.KnownRequest{}); !errors.Is(err, campaign.ErrVersionConflict) {
		t.Errorf("an old version: got error %v", err)
	}
	second = restored
	if _, err := restore(campaign.KnownRequest{}); err != nil {
		t.Errorf("after the request has ended: got error %v", err)
	}
}

func TestStoppedAndDeclinedAreEvents(t *testing.T) {
	pool := newSegmentTestPool(t)
	addOtherUser(t, pool)
	campaigns := NewCampaigns(pool)
	addCustomersFromRize(t, pool, 1)
	id := approveOnly(t, pool)
	stop(t, pool, id)
	expectStory(t, readHistory(t, pool, id, campaign.HistoryRequest{}, 25), "1 created v1 tester",
		`2 approved v1 tester {"gaps_accepted": false, "groups_accepted": false, "everyone_accepted": false, "fallbacks_accepted": []}`, "3 stopped v1 tester")

	declined := createCampaign(t, campaigns, everyone)
	for range 2 {
		if err := campaigns.Decline(t.Context(), declined.ID, otherUser, "fraud"); err != nil {
			t.Fatal(err)
		}
	}
	expectStory(t, readHistory(t, pool, declined.ID, campaign.HistoryRequest{}, 25), "1 created v1 tester", `2 declined v1 other {"reason": "fraud"}`)
}

func TestEditsInARowAreOneLine(t *testing.T) {
	pool := newSegmentTestPool(t)
	addOtherUser(t, pool)
	campaigns := NewCampaigns(pool)
	current := createCampaign(t, campaigns, everyone)
	save := func(by account.UserID, sms string) { current = edit(t, campaigns, by, current, saying(sms), 0) }
	save(testUser, "a")
	save(testUser, "b")
	changeHistory(t, pool, "UPDATE campaign_events SET at = at - interval '9 minutes 50 seconds'")
	save(testUser, "c") // Still the same edit.
	changeHistory(t, pool, "UPDATE campaign_events SET at = at - interval '10 minutes 1 second'")
	save(testUser, "d")
	save(otherUser, "e")
	save(testUser, "f")
	save(testUser, "a")

	grouped := readHistory(t, pool, current.ID, campaign.HistoryRequest{}, 25)
	expectStory(t, grouped, "1 created v1 tester", "4 edited v4 tester x3", "5 edited v5 tester", "6 edited v6 other", "8 edited v8 tester x2")
	if line := grouped.Events[3]; *line.PreviousVersion != 1 || line.GroupStart != 2 || line.At.Sub(line.BeganAt) < 9*time.Minute {
		t.Errorf("the first group: got %+v", line)
	}
	if every := readHistory(t, pool, current.ID, campaign.HistoryRequest{EverySave: true}, 25); len(every.Events) != 8 || every.Events[0].Saves != 1 || every.Events[0].GroupStart != 7 || *every.Events[0].PreviousVersion != 7 {
		t.Errorf("one by one: got %+v", every)
	}

	// Pages do not move when something is added.
	for _, everySave := range []bool{false, true} {
		whole := storyOf(readHistory(t, pool, current.ID, campaign.HistoryRequest{EverySave: everySave}, 25))
		var pages []string
		request := campaign.HistoryRequest{EverySave: everySave}
		for range 10 {
			page := readHistory(t, pool, current.ID, request, 2)
			pages = append(storyOf(page), pages...)
			if request.Before == 0 {
				save(otherUser, "later")
			}
			if request.Before = page.Before; page.Before == 0 {
				break
			}
		}
		if !slices.Equal(pages, whole) {
			t.Errorf("every save %t: the pages are\n%s\nwant\n%s", everySave, strings.Join(pages, "\n"), strings.Join(whole, "\n"))
		}
	}
}

func TestTheHistoryNamesTheChanges(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	current := createCampaign(t, campaigns, everyone)
	draft := saying("yeni")
	draft.Rule = inAdana.Rule
	draft.AngleB = content.Reminder
	b := turkishText
	b.Variant = content.B
	draft.Texts = append(draft.Texts, b)
	current = edit(t, campaigns, testUser, current, draft, 0)

	events := readHistory(t, pool, current.ID, campaign.HistoryRequest{}, 25).Events
	want := &campaign.Changes{Rule: true, AngleB: true, Texts: []campaign.TextChange{
		{Language: "tr", Variant: "a", Change: "edited"}, {Language: "tr", Variant: "b", Change: "added"},
	}}
	if got := events[0].Changes; !reflect.DeepEqual(got, want) {
		t.Errorf("got changes %+v, want %+v", got, want)
	}
	if events[1].Changes != nil || events[1].PreviousVersion != nil {
		t.Errorf("the creation has changed something: %+v", events[1])
	}
}

func TestTheHistoryCannotBeChanged(t *testing.T) {
	pool := newSegmentTestPool(t)
	createCampaign(t, NewCampaigns(pool), everyone)
	for _, statement := range []string{
		"UPDATE campaign_events SET actor_id = NULL", "DELETE FROM campaign_events", "TRUNCATE campaign_events", "TRUNCATE campaigns CASCADE",
	} {
		if _, err := pool.Exec(t.Context(), statement); err == nil || !strings.Contains(err.Error(), "cannot be changed") {
			t.Errorf("%s: got error %v", statement, err)
		}
	}
}

// Without its event, a change must not happen either.
func TestNoChangeWithoutItsEvent(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	draft, approved := createCampaign(t, campaigns, everyone), createCampaign(t, campaigns, everyone)
	if _, err := campaigns.Approve(t.Context(), approved.ID, testUser, campaign.Approval{Version: 1}); err != nil {
		t.Fatal(err)
	}
	const fingerprint = `SELECT md5(string_agg(c::text || (SELECT string_agg(x::text, '' ORDER BY x::text) FROM campaign_contents x WHERE campaign_id = c.id), '' ORDER BY id)) FROM campaigns c`
	read := func() (state string) {
		if err := pool.QueryRow(t.Context(), fingerprint).Scan(&state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	before := read()
	execute(t, pool, "ALTER TABLE campaign_events ADD CONSTRAINT nothing_more CHECK (false) NOT VALID")

	for name, change := range map[string]func(ctx context.Context) error{
		"create": func(ctx context.Context) error {
			_, err := campaigns.Create(ctx, testUser, campaign.Origin{Brief: "b", Language: "tr", Unsupported: []segment.Gap{}}, everyone)
			return err
		},
		"update": func(ctx context.Context) error {
			_, err := campaigns.Update(ctx, draft.ID, testUser, campaign.Edit{Before: draft, After: campaign.Snapshot{Draft: inAdana, Unsupported: []segment.Gap{}}})
			return err
		},
		"request": func(ctx context.Context) error {
			_, err := campaigns.RequestApproval(ctx, draft.ID, testUser, 1)
			return err
		},
		"approve": func(ctx context.Context) error {
			_, err := campaigns.Approve(ctx, draft.ID, testUser, campaign.Approval{Version: 1})
			return err
		},
		"decline": func(ctx context.Context) error { return campaigns.Decline(ctx, draft.ID, testUser, "fraud") },
		"stop": func(ctx context.Context) error {
			_, err := campaigns.Stop(ctx, approved.ID, testUser)
			return err
		},
	} {
		if err := change(t.Context()); err == nil || read() != before {
			t.Errorf("%s: got error %v, changed %t", name, err, read() != before)
		}
	}
}

func TestEventsOfManyPeopleAtOnce(t *testing.T) {
	pool := newSegmentTestPool(t)
	addOtherUser(t, pool)
	campaigns := NewCampaigns(pool)
	id := createCampaign(t, campaigns, everyone).ID

	var saved, requested int
	var mutex sync.Mutex
	var people sync.WaitGroup
	for i := range 8 {
		by := []account.UserID{testUser, otherUser}[i%2]
		people.Go(func() {
			for n := range 15 {
				before, err := campaigns.Get(t.Context(), id)
				if err != nil {
					t.Error(err)
					return
				}
				if n%5 == 4 {
					// The one who finds the request made already is told so as well.
					_, _ = campaigns.RequestApproval(t.Context(), id, by, before.Version)
					continue
				}
				draft := saying(fmt.Sprintf("%d %d", i, n))
				_, err = campaigns.Update(t.Context(), id, by, campaign.Edit{
					Before: before, After: campaign.Snapshot{Draft: draft, Unsupported: before.Unsupported}, KnownRequest: campaign.KnownRequest{At: before.RequestedAt},
				})
				if err != nil && !errors.Is(err, campaign.ErrVersionConflict) && !errors.Is(err, campaign.ErrRequestChanged) {
					t.Error(err)
				}
				if err == nil {
					mutex.Lock()
					saved++
					mutex.Unlock()
				}
			}
		})
	}
	people.Wait()

	current, err := campaigns.Get(t.Context(), id)
	if err != nil || current.Version != saved+1 {
		t.Fatalf("version %d after %d saves, error %v", current.Version, saved, err)
	}
	// From the oldest on: numbers and versions without a gap, and a request ends
	// exactly when the next edit comes.
	events := readHistory(t, pool, id, campaign.HistoryRequest{EverySave: true}, 1000).Events
	version, open := 0, false
	for i, event := range slices.Backward(events) {
		if event.Number != len(events)-i {
			t.Fatalf("event %d is at place %d", event.Number, len(events)-i)
		}
		switch event.Kind {
		case campaign.EventApprovalRequested:
			open = true
			requested++
		case campaign.EventRequestEnded:
			open = false
		default:
			version++
			if open {
				t.Errorf("version %d was saved before the request had ended", event.Version)
			}
		}
		if event.Version != version {
			t.Errorf("event %d has version %d, want %d", event.Number, event.Version, version)
		}
	}
	if version != current.Version {
		t.Errorf("the history ends with version %d, want %d", version, current.Version)
	}
	t.Logf("%d saves, %d requests", saved, requested)
}

func TestADraftThatAnOlderReleaseHasSavedIsKept(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	created := createCampaign(t, campaigns, everyone)
	execute(t, pool, "UPDATE campaigns SET version = 2; UPDATE campaign_contents SET sms = 'eski sürümden'")
	before, err := campaigns.Get(t.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	edit(t, campaigns, testUser, before, saying("yeni"), 0)
	expectStory(t, readHistory(t, pool, created.ID, campaign.HistoryRequest{}, 25), "1 created v1 tester", "2 tracking_started v2 -", "3 edited v3 tester")
	if kept, err := campaigns.Revision(t.Context(), created.ID, 2); err != nil || kept.Texts[0].SMS != "eski sürümden" {
		t.Errorf("got %+v, error %v", kept, err)
	}
}

func TestALongHistoryReadsFewPages(t *testing.T) {
	pool := newTestPool(t)
	id := createCampaign(t, NewCampaigns(pool), everyone).ID
	execute(t, pool, `
		INSERT INTO campaign_events (campaign_id, number, group_start, version, kind, actor_id, draft)
		SELECT '`+id+`', n, n - (n - 2) % 1000, n, 'edited', '`+string(testUser)+`', (SELECT draft FROM campaign_events)
		FROM generate_series(2, 20001) n`)
	execute(t, pool, "VACUUM ANALYZE campaign_events")
	history := readHistory(t, pool, id, campaign.HistoryRequest{}, 25)
	if len(history.Events) != 21 || history.Events[0].Saves != 1000 {
		t.Fatalf("got %d lines, the first with %d saves", len(history.Events), history.Events[0].Saves)
	}
	if pages := countPages(t, pool, historyQuery, id, 1<<31-1, false, 26); pages > 600 {
		t.Errorf("reads %d pages", pages)
	}
}

func TestOlderCampaignsGetTheHistoryThatIsKnown(t *testing.T) {
	pool := newSegmentTestPool(t)
	addOtherUser(t, pool)
	migrator := newTestMigrator(t)
	if _, err := migrator.DownTo(t.Context(), beforeHistory); err != nil {
		t.Fatal(err)
	}
	pool.Reset()
	insert := func(brief, columns, values string) string {
		var id string
		err := pool.QueryRow(t.Context(), `INSERT INTO campaigns (brief, rule, unsupported, language, created_by, created_at`+columns+`)
			VALUES ($1, '{"conditions":[]}', '[]', 'tr', $2, now() - interval '3 days'`+values+`) RETURNING id::text`, brief, testUser).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		execute(t, pool, `INSERT INTO campaign_contents (campaign_id, language, variant, sms, email_subject, email_body) VALUES ('`+id+`', 'tr', 'a', '`+brief+`', '', '')`)
		return id
	}
	other := "'" + string(otherUser) + "'"
	fresh := insert("fresh", "", "")
	edited := insert("edited", ", version, approval_requested_at, approval_requested_by, approval_requested_version", ", 4, now() - interval '2 days', "+other+", 3")
	planned := insert("planned", ", approved_at, approved_by, scheduled_at, stopped_at, stopped_by, gaps_accepted",
		", now() - interval '1 day', "+other+", '2099-01-01T00:00:00Z', now(), "+other+", true")
	stopped := insert("stopped", ", version, approved_at, stopped_at", ", 2, now() - interval '1 day', now()")
	execute(t, pool, `INSERT INTO campaigns (brief, rule, unsupported, language) SELECT 'many', '{"conditions":[]}', '[]', 'tr' FROM generate_series(1, 2500)`)

	// The migration is interrupted in its second thousand, and run again.
	execute(t, pool, `
		CREATE FUNCTION fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF (SELECT count(*) FROM campaign_events) > 2000 THEN RAISE EXCEPTION 'interrupted'; END IF;
			RETURN NEW;
		END $$;
		CREATE FUNCTION add_failure() RETURNS event_trigger LANGUAGE plpgsql AS $$ BEGIN
			IF to_regclass('campaign_events') IS NOT NULL AND NOT EXISTS (SELECT FROM pg_trigger WHERE tgname = 'fail') THEN
				CREATE TRIGGER fail BEFORE INSERT ON campaign_events FOR EACH ROW EXECUTE FUNCTION fail();
			END IF;
		END $$;
		CREATE EVENT TRIGGER add_failure ON ddl_command_end WHEN TAG IN ('CREATE TABLE') EXECUTE FUNCTION add_failure()`)
	cleanUp(t, pool, "DROP EVENT TRIGGER IF EXISTS add_failure; DROP FUNCTION add_failure; DROP FUNCTION fail CASCADE")
	if _, err := migrator.Up(t.Context()); err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("got error %v, want the interruption", err)
	}
	assertRowCount(t, pool, "campaign_events", 1008) // 1,000 campaigns, and 8 more events of the first four.
	execute(t, pool, "DROP EVENT TRIGGER add_failure; DROP TRIGGER fail ON campaign_events")
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	pool.Reset()
	assertRowCount(t, pool, "campaigns c WHERE NOT EXISTS (SELECT FROM campaign_events WHERE campaign_id = c.id AND version = c.version AND draft IS NOT NULL)", 0)
	assertRowCount(t, pool, "campaign_events", 2512)

	known := `{"gaps_accepted": false, "fallbacks_accepted": []}`
	for id, want := range map[string][]string{
		fresh:  {"1 created v1 tester"},
		edited: {"1 created v1 tester", "2 approval_requested v3 other", "3 tracking_started v4 -"},
		planned: {"1 created v1 tester", `2 approved v1 other {"gaps_accepted": true, "fallbacks_accepted": []}`,
			`3 scheduled v1 other {"scheduled_at": "2099-01-01T00:00:00+00:00"}`, "4 cancelled v1 other"},
		stopped: {"1 created v1 tester", "2 approved v2 - " + known, "3 stopped v2 -", "4 tracking_started v2 -"},
	} {
		expectStory(t, readHistory(t, pool, id, campaign.HistoryRequest{}, 25), want...)
	}

	// The draft that the migration has kept is what the application reads.
	campaigns := NewCampaigns(pool)
	current, err := campaigns.Get(t.Context(), edited)
	if err != nil {
		t.Fatal(err)
	}
	if kept, err := campaigns.Revision(t.Context(), edited, 4); err != nil || !reflect.DeepEqual(kept.Snapshot, current.Snapshot()) {
		t.Errorf("got %+v, error %v, want %+v", kept.Snapshot, err, current.Snapshot())
	}
	edit(t, campaigns, testUser, current, saying("sonra"), 0)
	expectStory(t, readHistory(t, pool, edited, campaign.HistoryRequest{}, 1), "4 edited v5 tester")

	for range 2 {
		if _, err := migrator.DownTo(t.Context(), beforeHistory); err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.Up(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}
