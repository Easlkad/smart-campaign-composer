package postgres

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/seed"
	"smart-campaign-composer/internal/segment"
)

func TestEverybodyGetsTheTextOfTheirLanguage(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns, messages := NewCampaigns(pool), NewMessages(pool)
	draft := everyone
	draft.Texts = []campaign.Text{turkishText, englishText}
	id := createCampaign(t, campaigns, draft).ID
	if _, err := campaigns.Approve(t.Context(), id, testUser, campaign.Approval{Version: 1}); err != nil {
		t.Fatal(err)
	}
	// What somebody speaks later does not change what they were promised.
	execute(t, pool, `UPDATE customers SET language = 'en'`)
	prepareAll(t, pool)

	// Derya speaks German, so she gets the main language.
	want := map[string]content.Content{"Ada": turkishText.Content, "Bora": englishText.Content, "Derya": turkishText.Content}
	first := claim(t, messages, delivery.Email)
	if len(first) != len(want) {
		t.Fatalf("got %d messages, want %d", len(first), len(want))
	}
	for _, message := range first {
		if name := message.Recipient.FirstName; message.Content != want[name] {
			t.Errorf("%s gets %+v, want %+v", name, message.Content, want[name])
		}
		finish(t, messages, message, delivery.Result{Status: delivery.Pending, UsedAttempt: true})
	}
	for _, message := range claim(t, messages, delivery.Email) {
		if name := message.Recipient.FirstName; message.Content != want[name] {
			t.Errorf("%s gets another text on the second attempt: %+v", name, message.Content)
		}
	}
}

// The service has already checked this. Somebody may have joined since then.
func TestNoMessageIsQueuedWithoutAText(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	draft := everyone
	draft.Texts = []campaign.Text{englishText}
	id := createCampaign(t, campaigns, draft).ID

	_, err := campaigns.Approve(t.Context(), id, testUser, campaign.Approval{Version: 1})
	if missing, ok := errors.AsType[*campaign.MissingTextsError](err); !ok || !slices.Equal(missing.Languages, []string{"tr"}) {
		t.Errorf("got error %v, want the Turkish text to be missing", err)
	}
	assertRowCount(t, pool, "recipient_parts", 0)
}

func TestAcceptedFallbacksAreRemembered(t *testing.T) {
	campaigns := NewCampaigns(newSegmentTestPool(t))
	id := createCampaign(t, campaigns, everyone).ID

	got, err := campaigns.Approve(t.Context(), id, testUser, campaign.Approval{Version: 1, FallbacksAccepted: []string{"en"}})
	if err != nil || !slices.Equal(got.FallbacksAccepted, []string{"en"}) {
		t.Errorf("got %q, error %v", got.FallbacksAccepted, err)
	}
}

// oldRows is what the application wrote when a campaign had one text.
const oldRows = `
	INSERT INTO customers (id, first_name, last_name, email, phone, city)
	VALUES ('00000000-0000-7000-8000-000000000001', 'Ada', 'A', 'ada.a.11@example.com', '+900000000011', 'Ankara'),
		('00000000-0000-7000-8000-000000000002', 'Bora', 'B', 'bora@firma.test', '+900000000016', 'Ankara');
	INSERT INTO channel_consents (customer_id, channel, granted) SELECT id, 'sms', true FROM customers;
	INSERT INTO campaigns (id, brief, unsupported, rule, sms, email_subject, email_body, version, approved_at)
	VALUES ('00000000-0000-7000-8000-00000000000a', 'taslak', '[]', '{"conditions":[]}', 'Taslak', 'Konu 1', 'Metin 1', 3, NULL),
		('00000000-0000-7000-8000-00000000000b', 'onaylı', '[]', '{"conditions":[]}', 'Selam {{first_name}}', 'Konu 2', 'Metin 2', 5, now());
	INSERT INTO messages (campaign_id, customer_id, channel) SELECT '00000000-0000-7000-8000-00000000000b', id, 'sms' FROM customers;`

func TestOldCampaignsKeepTheirTexts(t *testing.T) {
	const beforeLanguages = 10
	pool := newTestPool(t)
	migrator := newTestMigrator(t)
	if _, err := migrator.DownTo(t.Context(), beforeLanguages); err != nil {
		t.Fatal(err)
	}
	execute(t, pool, oldRows)
	readOldTexts := func() []string {
		t.Helper()
		rows, err := pool.Query(t.Context(), `SELECT concat_ws('|', sms, email_subject, email_body, version) FROM campaigns ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		texts, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return texts
	}
	before := readOldTexts()
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	pool.Reset() // The old connections remember the columns of before.

	campaigns := NewCampaigns(pool)
	draft, err := campaigns.Get(t.Context(), "00000000-0000-7000-8000-00000000000a")
	want := []campaign.Text{{Language: "tr", Variant: content.A, Content: content.Content{SMS: "Taslak", EmailSubject: "Konu 1", EmailBody: "Metin 1"}, Edited: true}}
	if err != nil || draft.Version != 3 || draft.Language != "tr" || !slices.Equal(draft.Texts, want) {
		t.Errorf("got draft %+v, error %v", draft, err)
	}
	// What was waiting is still sent, with the same text for everybody.
	waiting := claim(t, NewMessages(pool), delivery.SMS)
	if len(waiting) != 2 || waiting[0].Content.SMS != "Selam {{first_name}}" || waiting[1].Content.SMS != "Selam {{first_name}}" {
		t.Errorf("got messages %+v", waiting)
	}

	// Only the fake customers of the seed get a language.
	filled, err := FillSeedLanguages(t.Context(), pool, 100)
	if err != nil || filled != 1 {
		t.Errorf("filled %d languages, error %v, want 1", filled, err)
	}
	var known string
	err = pool.QueryRow(t.Context(), `SELECT string_agg(first_name || ' ' || coalesce(language, '?'), ', ' ORDER BY first_name) FROM customers`).Scan(&known)
	if err != nil || known != "Ada en, Bora ?" {
		t.Errorf("got %q, error %v", known, err)
	}

	if _, err := migrator.DownTo(t.Context(), beforeLanguages); err != nil {
		t.Fatal(err)
	}
	pool.Reset()
	if after := readOldTexts(); !slices.Equal(after, before) {
		t.Errorf("got %q after the rollback, want %q", after, before)
	}
}

func TestSeededCustomersSpeakSixLanguages(t *testing.T) {
	pool := newTestPool(t)
	if _, err := InsertSeed(t.Context(), pool, seed.Generate(1, time.Now(), 200)); err != nil {
		t.Fatal(err)
	}
	var count string
	err := pool.QueryRow(t.Context(), `
		SELECT string_agg(language || ' ' || people, ', ' ORDER BY language)
		FROM (SELECT language, count(*) AS people FROM customers GROUP BY language) c`).Scan(&count)
	if err != nil || count != "de 4, en 22, es 2, fr 2, it 2, tr 168" {
		t.Errorf("got %q, error %v", count, err)
	}
}

func TestTheChosenLanguagesAreKept(t *testing.T) {
	campaigns := NewCampaigns(newTestPool(t))
	draft := everyone
	draft.Languages = []string{"tr", "fr"}
	created := createCampaign(t, campaigns, draft)
	if !slices.Equal(created.Languages, draft.Languages) {
		t.Fatalf("created with %q", created.Languages)
	}
	edit := campaign.Edit{Before: created, After: created.Snapshot()}
	edit.After.Languages = []string{"tr"}
	edit.After.Instructions = []compose.Instruction{{Text: "Kısalt", Scope: &compose.Scope{Channels: []compose.Channel{compose.SMS}}}}
	edited, err := campaigns.Update(t.Context(), created.ID, testUser, edit)
	if err != nil || !slices.Equal(edited.Languages, []string{"tr"}) {
		t.Fatalf("edited to %q, error %v", edited.Languages, err)
	}
	if !reflect.DeepEqual(edited.Instructions, edit.After.Instructions) {
		t.Errorf("edited to %+v", edited.Instructions)
	}
	revision, err := campaigns.Revision(t.Context(), created.ID, 1)
	if err != nil || !slices.Equal(revision.Languages, draft.Languages) {
		t.Errorf("version 1 has %q, error %v", revision.Languages, err)
	}
	history, err := campaigns.History(t.Context(), created.ID, campaign.HistoryRequest{}, 10)
	if err != nil || !history.Events[0].Changes.Languages || !history.Events[0].Changes.Instructions {
		t.Errorf("got %+v, error %v", history.Events, err)
	}
}

// What an older release has saved says nothing about languages.
func TestACampaignFromBeforeTheChoiceKeepsItsLanguages(t *testing.T) {
	pool := newTestPool(t)
	campaigns := NewCampaigns(pool)
	created := createCampaign(t, campaigns, everyone)
	execute(t, pool, `UPDATE campaigns SET languages = NULL, language = 'de'`)
	changeHistory(t, pool, `UPDATE campaign_events SET draft = draft - 'languages' - 'instructions'`)

	want := []string{"de", "tr", "en"}
	got, err := campaigns.Get(t.Context(), created.ID)
	if err != nil || !slices.Equal(got.Languages, want) {
		t.Fatalf("got %q, error %v, want %q", got.Languages, err, want)
	}
	if revision, err := campaigns.Revision(t.Context(), created.ID, 1); err != nil || !slices.Equal(revision.Languages, want) {
		t.Errorf("version 1 has %q, error %v", revision.Languages, err)
	}
	edit := campaign.Edit{Before: got, After: got.Snapshot()}
	edit.After.AngleB = content.Urgency
	if _, err := campaigns.Update(t.Context(), created.ID, testUser, edit); err != nil {
		t.Fatal(err)
	}
	history, err := campaigns.History(t.Context(), created.ID, campaign.HistoryRequest{}, 10)
	if err != nil || history.Events[0].Changes.Languages || history.Events[0].Changes.Instructions {
		t.Errorf("the history shows other languages: %+v, error %v", history.Events[0].Changes, err)
	}
}

// The readers of a text are what the audience shows as its contactable people.
func TestReadersMayBeContacted(t *testing.T) {
	pool := newSegmentTestPool(t)
	segments := NewSegments(pool)
	everybody := segment.Rule{Conditions: []segment.Condition{}}
	has := func(language string, languages ...string) bool {
		t.Helper()
		found, err := segments.HasReaders(t.Context(), everybody, content.Readers{Language: language, MainLanguage: "tr", Languages: languages})
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	// Bora is the only one who speaks English.
	if !has("en", "tr", "en") || has("fr", "tr", "fr") {
		t.Error("the readers do not depend on the language")
	}
	execute(t, pool, `UPDATE channel_consents SET granted = false WHERE customer_id IN (SELECT id FROM customers WHERE language = 'en')`)
	if has("en", "tr", "en") {
		t.Error("somebody without any consent counts as a reader")
	}
	execute(t, pool, `UPDATE customers SET language = 'en'`)
	if has("tr", "tr", "en") || !has("tr", "tr") {
		t.Error("the main text is for everybody whose language was not chosen, and only for them")
	}
}
