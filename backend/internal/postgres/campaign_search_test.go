package postgres

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
)

// addCampaigns writes one draft for each brief, a minute after the other, and
// returns their IDs.
func addCampaigns(t *testing.T, pool *pgxpool.Pool, briefs ...string) []string {
	t.Helper()
	ids := make([]string, len(briefs))
	for i, brief := range briefs {
		at := time.Now().Add(time.Duration(i-len(briefs)) * time.Minute)
		ids[i] = addCampaignAt(t, pool, brief, at)
	}
	return ids
}

// addCampaignAt makes the ID from the time as well. uuidv7 reads the clock
// itself, and could swap two campaigns that are a microsecond apart.
func addCampaignAt(t *testing.T, pool *pgxpool.Pool, brief string, at time.Time) string {
	t.Helper()
	newID := firstIDOf(at)
	binary.BigEndian.PutUint16(newID.Bytes[6:], 0x7000|uint16(at.Nanosecond()/1000%1000))
	rand.Read(newID.Bytes[8:])
	var id string
	err := pool.QueryRow(t.Context(), `
		INSERT INTO campaigns (id, brief, rule, unsupported, language, created_at, created_by)
		VALUES ($4, $1, '{"conditions":[]}', '[]', 'tr', $2, $3) RETURNING id::text`, brief, at, testUser, newID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func search(t *testing.T, pool *pgxpool.Pool, wanted campaign.Search, pageLength int) campaign.Page {
	t.Helper()
	page, err := NewCampaigns(pool).Search(t.Context(), wanted, pageLength, 1000)
	if err != nil {
		t.Fatalf("%+v: %v", wanted, err)
	}
	return page
}

func idsOf(page campaign.Page) []string {
	ids := []string{}
	for _, line := range page.Campaigns {
		ids = append(ids, line.ID)
	}
	return ids
}

func TestEveryCampaignIsFoundByItsState(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 3)
	changes := map[campaign.State]string{
		campaign.StateDraft:     "approval_requested_at = now(), approval_requested_version = version - 1",
		campaign.StateRequested: "approval_requested_at = now(), approval_requested_version = version",
		campaign.StateDeclined:  "declined = 'fraud', approval_requested_at = now(), approval_requested_version = version",
		campaign.StateScheduled: "approved_at = now(), scheduled_at = now() + interval '1 hour'",
		campaign.StateCancelled: "approved_at = now(), scheduled_at = now() + interval '1 hour', stopped_at = now()",
		campaign.StateSending:   "approved_at = now()",
		campaign.StateFinished:  "approved_at = now(), scheduled_at = now() - interval '1 hour'",
		campaign.StateStopping:  "approved_at = now(), stopped_at = now()",
		campaign.StateStopped:   "approved_at = now(), stopped_at = now(), final_messages = 0, final_sent = 0",
	}
	idOf := map[campaign.State]string{}
	for _, state := range campaign.States {
		id := addCampaigns(t, pool, string(state))[0]
		idOf[state] = id
		execute(t, pool, "UPDATE campaigns SET "+changes[state]+" WHERE id = '"+id+"'")
	}
	// One waits for its message, the other one for people without any yet.
	execute(t, pool, `
		INSERT INTO messages (campaign_id, customer_id, channel, language, variant) SELECT '`+idOf[campaign.StateStopping]+`', id, 'sms', 'tr', 'a' FROM customers LIMIT 1;
		INSERT INTO recipient_parts (campaign_id, channel, language, variant, position, customer_ids) SELECT '`+idOf[campaign.StateSending]+`', 'sms', 'tr', 'a', 0, array_agg(id) FROM customers;
		INSERT INTO messages (campaign_id, customer_id, channel, language, variant, status, finished_at) SELECT '`+idOf[campaign.StateFinished]+`', id, 'sms', 'tr', 'a', 'sent', now() FROM customers ORDER BY id LIMIT 1;
		INSERT INTO recipient_parts (campaign_id, channel, language, variant, position, customer_ids, set_aside_at) SELECT '`+idOf[campaign.StateFinished]+`', 'sms', 'tr', 'a', 0, array_agg(id), now() FROM (SELECT id FROM customers ORDER BY id OFFSET 1) others`)

	for _, state := range campaign.States {
		page := search(t, pool, campaign.Search{States: []campaign.State{state}}, 25)
		if len(page.Campaigns) != 1 || page.Total != 1 || page.Campaigns[0].ID != idOf[state] || page.Campaigns[0].State != state {
			t.Errorf("%s: got %+v", state, page)
		}
	}
	two := search(t, pool, campaign.Search{States: []campaign.State{campaign.StateSending, campaign.StateDraft}}, 25)
	if got := idsOf(two); two.Total != 2 || !slices.Contains(got, idOf[campaign.StateSending]) || !slices.Contains(got, idOf[campaign.StateDraft]) {
		t.Errorf("two states: got %+v", two)
	}
	if all := search(t, pool, campaign.Search{States: campaign.States}, 25); all.Total != len(campaign.States) {
		t.Errorf("all states: got %d campaigns, want %d", all.Total, len(campaign.States))
	}
	// The short list says the same.
	list, err := NewCampaigns(pool).List(t.Context(), 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range list {
		if line.Brief != string(line.State) {
			t.Errorf("list: got state %s, want %s", line.State, line.Brief)
		}
	}
}

func TestSearchInBriefs(t *testing.T) {
	pool := newTestPool(t)
	ids := addCampaigns(t, pool,
		"İSTANBUL'daki MÜŞTERİLERE %30 indirim",
		"Instagram takipçilerine ılık çay",
		"INVITE everybody, 30 days",
		"kod A_B \\ bitti "+strings.Repeat("uzun ", 300)+"SONUNDA",
		"I\u0307zmir ve S\u0327ile", // Letters with separate marks.
	)
	for text, want := range map[string][]int{
		"istanbul": {0}, "müşteri": {0}, "MÜŞTERİLERE": {0}, "şterile": {0}, "%30": {0}, "30": {2, 0},
		"instagram": {1}, "INSTAGRAM": {1}, "ILIK": {1}, "ılık": {1}, "invite": {2}, "sonunda": {3},
		"a_b": {3}, "a%b": {}, "a.b": {}, "\\": {3}, "%": {0}, "_": {3}, "musteri": {}, "' OR true --": {},
		"izmir": {4}, "şile": {4}, "I\u0307STANBUL": {0},
	} {
		expected := []string{}
		for _, i := range want {
			expected = append(expected, ids[i])
		}
		page := search(t, pool, campaign.Search{Text: text}, 25)
		if got := idsOf(page); !slices.Equal(got, expected) || page.Total != len(want) {
			t.Errorf("%q: found %d of %d, want the briefs %v", text, len(got), page.Total, want)
		}
	}
}

func TestSearchByPersonAndDay(t *testing.T) {
	pool := newTestPool(t)
	execute(t, pool, `INSERT INTO users (username, name, role, password_hash, disabled_at) VALUES
		('cigdem', 'Çiğdem', 'marketer', '', now()), ('can', 'Can', 'marketer', '', NULL), ('deniz', 'Deniz', 'marketer', '', NULL), ('nobody', 'Aaa', 'marketer', '', NULL)`)
	midnight := time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC) // In Turkey.
	before := addCampaignAt(t, pool, "before", midnight.Add(-time.Microsecond))
	first := addCampaignAt(t, pool, "first", midnight)
	last := addCampaignAt(t, pool, "last", midnight.Add(24*time.Hour-time.Microsecond))
	after := addCampaignAt(t, pool, "after", midnight.Add(24*time.Hour))
	for id, username := range map[string]string{before: "cigdem", first: "can", last: "deniz"} {
		execute(t, pool, "UPDATE campaigns SET created_by = (SELECT id FROM users WHERE username = '"+username+"') WHERE id = '"+id+"'")
	}
	execute(t, pool, "UPDATE campaigns SET created_by = NULL WHERE id = '"+after+"'")

	next := midnight.Add(24 * time.Hour)
	for name, tt := range map[string]struct {
		search campaign.Search
		want   []string
	}{
		"the day":                {campaign.Search{CreatedFrom: midnight, CreatedBefore: next}, []string{last, first}},
		"since":                  {campaign.Search{CreatedFrom: midnight}, []string{after, last, first}},
		"until, oldest first":    {campaign.Search{CreatedBefore: next, OldestFirst: true}, []string{before, first, last}},
		"a person":               {campaign.Search{CreatedBy: "cigdem"}, []string{before}},
		"a person, other day":    {campaign.Search{CreatedBy: "cigdem", CreatedFrom: midnight}, []string{}},
		"somebody unknown":       {campaign.Search{CreatedBy: "x"}, []string{}},
		"everything at once":     {campaign.Search{Text: "LAST", States: []campaign.State{campaign.StateDraft}, CreatedBy: "deniz", CreatedFrom: midnight, CreatedBefore: next}, []string{last}},
		"before there was a day": {campaign.Search{CreatedBefore: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)}, []string{}},
	} {
		if page := search(t, pool, tt.search, 25); !slices.Equal(idsOf(page), tt.want) || page.Total != len(tt.want) {
			t.Errorf("%s: got %d of %d campaigns, want %d", name, len(page.Campaigns), page.Total, len(tt.want))
		}
	}

	creators, err := NewCampaigns(pool).Creators(t.Context())
	want := []campaign.Person{{Username: "can", Name: "Can"}, {Username: "cigdem", Name: "Çiğdem"}, {Username: "deniz", Name: "Deniz"}}
	if err != nil || !slices.Equal(creators, want) {
		t.Errorf("got creators %v, error %v, want %v", creators, err, want)
	}
}

func TestWalkingThroughThePages(t *testing.T) {
	pool := newTestPool(t)
	var briefs []string
	for i := range 23 {
		briefs = append(briefs, map[bool]string{true: "wanted", false: "other"}[i%2 == 0])
	}
	all := addCampaigns(t, pool, briefs...)
	var wanted []string // 12 of them, the oldest first.
	for i := 0; i < len(all); i += 2 {
		wanted = append(wanted, all[i])
	}

	for _, oldestFirst := range []bool{true, false} {
		filter := campaign.Search{Text: "wanted", OldestFirst: oldestFirst}
		want := slices.Clone(wanted)
		if !oldestFirst {
			slices.Reverse(want)
		}
		pages := []campaign.Page{search(t, pool, filter, 5)}
		for pages[len(pages)-1].Next != nil {
			filter.Cursor = pages[len(pages)-1].Next
			pages = append(pages, search(t, pool, filter, 5))
		}
		var got []string
		for _, page := range pages {
			got = append(got, idsOf(page)...)
			if page.Total != 12 || page.TotalIsMinimum {
				t.Errorf("got total %d", page.Total)
			}
		}
		if len(pages) != 3 || !slices.Equal(got, want) || pages[0].Previous != nil {
			t.Fatalf("oldest first %t: got %d pages with %d campaigns", oldestFirst, len(pages), len(got))
		}
		for i := 2; i > 0; i-- {
			filter.Cursor = pages[i].Previous
			if back := search(t, pool, filter, 5); !slices.Equal(idsOf(back), idsOf(pages[i-1])) || back.Next == nil || (back.Previous == nil) != (i == 1) {
				t.Errorf("oldest first %t: back to page %d: got %+v", oldestFirst, i, back)
			}
		}
	}

	// A page does not move when a campaign is added, or when the campaign of its
	// cursor does not match anymore.
	filter := campaign.Search{Text: "wanted"}
	first := search(t, pool, filter, 5)
	filter.Cursor = first.Next
	second := search(t, pool, filter, 5)
	added := addCampaignAt(t, pool, "wanted", time.Now())
	execute(t, pool, "UPDATE campaigns SET brief = 'other' WHERE id IN ('"+first.Next.CampaignID+"', '"+first.Campaigns[0].ID+"')")
	if again := search(t, pool, filter, 5); !slices.Equal(idsOf(again), idsOf(second)) {
		t.Errorf("the second page has moved: got %v, want %v", idsOf(again), idsOf(second))
	}
	// Going back finds only four now, and shows the full first page.
	filter.Cursor = second.Previous
	if back := search(t, pool, filter, 5); len(back.Campaigns) != 5 || back.Campaigns[0].ID != added || back.Previous != nil || back.Next == nil {
		t.Errorf("back at the beginning: got %+v", back)
	}
	filter.Cursor = &campaign.Cursor{CampaignID: all[0]}
	if end := search(t, pool, filter, 5); len(end.Campaigns) != 0 || end.Campaigns == nil || end.Previous != nil || end.Next != nil || end.Total != 11 {
		t.Errorf("behind the end: got %+v", end)
	}
}

func TestTheTotalEndsAtItsLimit(t *testing.T) {
	pool := newTestPool(t)
	addCampaigns(t, pool, "a", "a", "a", "a")
	for limit, want := range map[int]campaign.Page{5: {Total: 4}, 4: {Total: 4}, 3: {Total: 3, TotalIsMinimum: true}} {
		got, err := NewCampaigns(pool).Search(t.Context(), campaign.Search{}, 2, limit)
		if err != nil || got.Total != want.Total || got.TotalIsMinimum != want.TotalIsMinimum {
			t.Errorf("limit %d: got %d, minimum %t, error %v", limit, got.Total, got.TotalIsMinimum, err)
		}
	}
}

// Without their indexes, these searches read every campaign.
func TestSearchesReadFewPages(t *testing.T) {
	pool := newTestPool(t)
	execute(t, pool, `
		INSERT INTO users (username, name, role, password_hash) VALUES ('rare', 'Rare', 'marketer', '');
		INSERT INTO campaigns (id, brief, rule, unsupported, language, created_at, created_by)
		SELECT uuidv7(at - clock_timestamp()), CASE WHEN n = 100 THEN 'Zümrüt yüzük' ELSE md5(n::text) || ' ayakkabı indirimi ' || md5((-n)::text) END, '{"conditions":[]}', '[]', 'tr', at,
			CASE WHEN n = 200 THEN (SELECT id FROM users WHERE username = 'rare') ELSE '`+string(testUser)+`' END
		FROM (SELECT n, now() - n * interval '1 hour' AS at FROM generate_series(1, 20000) n) old`)
	execute(t, pool, "VACUUM ANALYZE campaigns")

	old := time.Now().Add(-15000 * time.Hour)
	for name, wanted := range map[string]campaign.Search{
		"a rare word": {Text: "zümrüt"}, "somebody with one campaign": {CreatedBy: "rare"}, "an old day": {CreatedFrom: old, CreatedBefore: old.Add(24 * time.Hour)},
		"running": {States: []campaign.State{campaign.StateSending, campaign.StateStopping}}, "requested": {States: []campaign.State{campaign.StateRequested}},
	} {
		query := newSearchQuery(wanted)
		if pages := countPages(t, pool, query.matchesSQL(1001), query.args...); pages > 100 {
			t.Errorf("%s: reads %d pages", name, pages)
		}
	}
}

// The last messages of a campaign must not take longer to find than the first.
func TestTheStateIsFoundWithoutReadingWhatWasSent(t *testing.T) {
	pool := newSegmentTestPool(t)
	id := approveFor(t, pool)
	execute(t, pool, `
		SET session_replication_role = replica;
		INSERT INTO messages (campaign_id, customer_id, channel, language, variant, status, claims, finished_at)
		SELECT '`+id+`', ('00000000-0000-7000-8000-' || lpad(n::text, 12, '0'))::uuid, 'sms', 'tr', 'a', 'sent', 1, now() FROM generate_series(1, 20000) n;
		RESET session_replication_role;
		-- Those that wait move to the end of the table.
		UPDATE messages SET claims = claims WHERE status = 'pending'`)
	execute(t, pool, "VACUUM ANALYZE messages")
	query := newSearchQuery(campaign.Search{States: []campaign.State{campaign.StateSending}})
	if pages := countPages(t, pool, query.matchesSQL(10), query.args...); pages > 100 {
		t.Errorf("reads %d pages", pages)
	}
}

func TestTheTextIndexIsUsedOnlyWhereItHelps(t *testing.T) {
	pool := newTestPool(t)
	// Any index looks better than reading the table.
	execute(t, pool, "ALTER DATABASE "+pool.Config().ConnConfig.Database+" SET enable_seqscan = off")
	cleanUp(t, pool, "ALTER DATABASE "+pool.Config().ConnConfig.Database+" RESET enable_seqscan")
	pool.Reset()
	for text, want := range map[string]bool{
		"indirim": true, "çay": true, "%30": true, "30%": true, "a bc": true,
		"zq": false, "ş": false, "30": false, "a%%": false, "---": false,
	} {
		query := newSearchQuery(campaign.Search{Text: text})
		rows, err := pool.Query(t.Context(), "EXPLAIN "+query.matchesSQL(1001), query.args...)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if plan := strings.Join(lines, "\n"); strings.Contains(plan, "campaigns_brief_idx") != want {
			t.Errorf("%q: want the index %t, got\n%s", text, want, plan)
		}
	}
}

func TestEveryStateHasACondition(t *testing.T) {
	var known []campaign.State
	for _, state := range states {
		known = append(known, state.name)
	}
	if len(known) != len(campaign.States) || slices.ContainsFunc(campaign.States, func(state campaign.State) bool { return !slices.Contains(known, state) }) {
		t.Errorf("got %v, want %v", known, campaign.States)
	}
}

// A campaign in the middle of its messages is found like the list shows it.
func TestARunningCampaignFinishes(t *testing.T) {
	pool := newSegmentTestPool(t)
	addCustomersFromRize(t, pool, 2)
	approveFor(t, pool, fromRize)
	messages := NewMessages(pool)
	for i, want := range []campaign.State{campaign.StateSending, campaign.StateSending, campaign.StateFinished} {
		page := search(t, pool, campaign.Search{States: []campaign.State{want}}, 25)
		if len(page.Campaigns) != 1 || page.Campaigns[0].State != want || (page.Campaigns[0].Waiting > 0) != (want == campaign.StateSending) {
			t.Errorf("after %d messages: got %s", i, fmt.Sprintf("%+v", page))
		}
		if i < 2 {
			finish(t, messages, claimPlaces(t, messages, 1)[0], delivery.Result{Status: delivery.Sent})
		}
	}
}
