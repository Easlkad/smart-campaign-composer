package postgres

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/segment"
)

var turkishTextB = campaign.Text{
	Language: "tr", Variant: content.B, Content: content.Content{SMS: "Bunu gördün mü?", EmailSubject: "Konu B", EmailBody: "Metin B"},
}

func testDraft() campaign.Draft {
	englishTextB := englishText
	englishTextB.Variant, englishTextB.SMS, englishTextB.EmailBody = content.B, "Have you seen this?", "Body B"
	draft := everyone
	draft.Texts = []campaign.Text{turkishText, turkishTextB, englishText, englishTextB}
	draft.AngleB = content.Curiosity
	return draft
}

// addRecipients adds customers who agreed to both channels.
func addRecipients(t *testing.T, pool *pgxpool.Pool, count int) {
	t.Helper()
	_, err := pool.Exec(t.Context(), `
		WITH added AS (
			INSERT INTO customers (first_name, last_name, email, phone, city, language)
			SELECT 'Ad', 'Soyad', 'many' || n || '@example.com', 'many' || n, 'Rize', CASE WHEN n % 2 = 0 THEN 'tr' ELSE 'en' END
			FROM generate_series(1, $1::int) n RETURNING id
		)
		INSERT INTO channel_consents (customer_id, channel, granted)
		SELECT id, channel, true FROM added, unnest(ARRAY['sms', 'email']) channel`, count)
	if err != nil {
		t.Fatal(err)
	}
}

func TestHalfOfThePeopleGetTextB(t *testing.T) {
	const people = 4000
	pool := newTestPool(t)
	addRecipients(t, pool, people)
	campaigns := NewCampaigns(pool)
	created := createCampaign(t, campaigns, testDraft())

	before, err := campaigns.CountVariants(t.Context(), created)
	if err != nil {
		t.Fatal(err)
	}
	// One campaign in millions is further away from the half than five
	// standard deviations.
	if b := before.B.People; b < people/2-160 || b > people/2+160 || before.A.People+b != people {
		t.Errorf("got %+v, want about one half each", before)
	}
	// Nobody has one text in the SMS and the other one in the email.
	if before.A.SMS != before.A.People || before.A.Email != before.A.People {
		t.Errorf("got %+v, want the same people on both channels", before)
	}

	approved, err := campaigns.Approve(t.Context(), created.ID, testUser, campaign.Approval{Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	if after, err := campaigns.CountVariants(t.Context(), approved); err != nil || after != before {
		t.Errorf("got %+v and error %v after the approval, want what was announced: %+v", after, err, before)
	}
	prepare(t, pool)
	if after, err := campaigns.CountVariants(t.Context(), approved); err != nil || after != before {
		t.Errorf("got %+v and error %v after the first messages, want %+v", after, err, before)
	}

	// Another campaign does not pick the same people for B again.
	second := createCampaign(t, campaigns, testDraft())
	if _, err := campaigns.Approve(t.Context(), second.ID, testUser, campaign.Approval{Version: 1}); err != nil {
		t.Fatal(err)
	}
	prepareAll(t, pool)
	var twice int
	err = pool.QueryRow(t.Context(), `
		SELECT count(*) FROM messages a JOIN messages b USING (customer_id, channel)
		WHERE a.channel = 'sms' AND a.campaign_id = $1 AND b.campaign_id = $2 AND a.variant = 'b' AND b.variant = 'b'`,
		created.ID, second.ID).Scan(&twice)
	if err != nil || twice < people/4-140 || twice > people/4+140 {
		t.Errorf("%d people got B twice, error %v, want about a quarter", twice, err)
	}
}

// A small audience may be divided unevenly, even one to nothing.
func TestNobodyIsLostInASmallTest(t *testing.T) {
	pool := newTestPool(t)
	addRecipients(t, pool, 1)
	campaigns := NewCampaigns(pool)
	for range 20 {
		got, err := campaigns.CountVariants(t.Context(), createCampaign(t, campaigns, testDraft()))
		if err != nil || got.A.People+got.B.People != 1 || got.A.SMS+got.B.SMS != 1 {
			t.Fatalf("got %+v, error %v", got, err)
		}
	}
}

func TestEverybodyKeepsTheirVariant(t *testing.T) {
	pool := newTestPool(t)
	addRecipients(t, pool, 20)
	campaigns, messages := NewCampaigns(pool), NewMessages(pool)
	id := createCampaign(t, campaigns, testDraft()).ID
	if _, err := campaigns.Approve(t.Context(), id, testUser, campaign.Approval{Version: 1}); err != nil {
		t.Fatal(err)
	}
	prepareAll(t, pool)
	texts := map[content.Content]bool{}
	for _, text := range testDraft().Texts {
		texts[text.Content] = true
	}

	got := map[string]content.Content{}
	for attempt := range 2 {
		for _, message := range claim(t, messages, delivery.SMS) {
			if !texts[message.Content] {
				t.Errorf("got the unknown text %+v", message.Content)
			}
			if attempt > 0 && got[message.ID] != message.Content {
				t.Errorf("the second attempt sends %+v instead of %+v", message.Content, got[message.ID])
			}
			got[message.ID] = message.Content
			finish(t, messages, message, delivery.Result{Status: delivery.Pending, UsedAttempt: true})
		}
	}
	if len(got) != 20 {
		t.Errorf("got %d messages, want 20", len(got))
	}
	var split int
	err := pool.QueryRow(t.Context(), `SELECT count(*) FROM (SELECT FROM messages GROUP BY customer_id HAVING count(DISTINCT variant) > 1) c`).Scan(&split)
	if err != nil || split != 0 {
		t.Errorf("%d people have both texts, error %v", split, err)
	}
}

func TestProgressOfATest(t *testing.T) {
	pool := newTestPool(t)
	addRecipients(t, pool, 30)
	campaigns := NewCampaigns(pool)
	id := createCampaign(t, campaigns, testDraft()).ID
	if _, err := campaigns.Approve(t.Context(), id, testUser, campaign.Approval{Version: 1}); err != nil {
		t.Fatal(err)
	}
	if early := progressOf(t, pool, id).Variants; early.A.Email.Preparing+early.B.Email.Preparing != 30 {
		t.Errorf("got %+v, want 30 emails to prepare", *early)
	}
	prepareAll(t, pool)
	execute(t, pool, `UPDATE messages SET status = 'sent' WHERE variant = 'b' AND channel = 'sms'`)

	got, err := campaigns.Progress(t.Context(), id)
	if err != nil || got.Variants == nil {
		t.Fatalf("got %+v, error %v, want the variants", got, err)
	}
	a, b := got.Variants.A, got.Variants.B
	if b.SMS.Sent != got.SMS.Sent || b.SMS.Waiting != 0 || a.SMS.Sent != 0 || a.SMS.Waiting != got.SMS.Waiting {
		t.Errorf("got %+v of %+v", *got.Variants, got.SMS)
	}
	if a.Email.Waiting+b.Email.Waiting != 30 {
		t.Errorf("got %d and %d emails, want 30 together", a.Email.Waiting, b.Email.Waiting)
	}
}

func TestChangingTheTestChangesTheVersion(t *testing.T) {
	campaigns := NewCampaigns(newTestPool(t))
	created := createCampaign(t, campaigns, everyone)
	if created.AngleB != "" {
		t.Errorf("got angle %q, want no test", created.AngleB)
	}
	edited := testDraft()
	edited.Texts[1].SMS = "Düzenlendi"
	for i, draft := range []campaign.Draft{testDraft(), edited, everyone} {
		got, err := updateCampaign(t, campaigns, created.ID, i+1, draft, []segment.Gap{})
		if err != nil || got.Version != i+2 || !reflect.DeepEqual(got.Draft, draft) {
			t.Errorf("step %d: got %+v, error %v, want %+v", i, got, err, draft)
		}
	}
}

func TestOldTextsBecomeTextA(t *testing.T) {
	const beforeTests = 11
	pool := newTestPool(t)
	addRecipients(t, pool, 2)
	migrator := newTestMigrator(t)
	if _, err := migrator.DownTo(t.Context(), beforeTests); err != nil {
		t.Fatal(err)
	}
	execute(t, pool, `
		INSERT INTO campaigns (id, brief, language, unsupported, rule, approved_at)
		VALUES ('00000000-0000-7000-8000-00000000000b', 'x', 'tr', '[]', '{"conditions":[]}', now());
		INSERT INTO campaign_contents VALUES
			('00000000-0000-7000-8000-00000000000b', 'tr', 'Selam', 'Konu', 'Metin'),
			('00000000-0000-7000-8000-00000000000b', 'en', 'Hi', 'Subject', 'Body');
		INSERT INTO messages (campaign_id, customer_id, channel, language)
		SELECT '00000000-0000-7000-8000-00000000000b', id, 'sms', language FROM customers;`)
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	pool.Reset()

	sent := map[string]bool{}
	for _, message := range claim(t, NewMessages(pool), delivery.SMS) {
		sent[message.Content.SMS] = true
	}
	if !reflect.DeepEqual(sent, map[string]bool{"Selam": true, "Hi": true}) {
		t.Errorf("got %v, want the old text of each language", sent)
	}

	campaigns := NewCampaigns(pool)
	test := createCampaign(t, campaigns, testDraft())
	if _, err := migrator.DownTo(t.Context(), beforeTests); err != nil {
		t.Fatal(err)
	}
	pool.Reset()
	var left string
	err := pool.QueryRow(t.Context(), `SELECT string_agg(sms, ', ' ORDER BY language) FROM campaign_contents WHERE campaign_id = $1`, test.ID).Scan(&left)
	if err != nil || left != englishText.SMS+", "+turkishText.SMS {
		t.Errorf("got %q after the rollback, error %v, want only text A", left, err)
	}
}

// The service has counted the audience before. Somebody may have joined since.
func TestNobodyGetsAnEmptyTextB(t *testing.T) {
	pool := newTestPool(t)
	addRecipients(t, pool, 2) // One speaks English, the other one Turkish.
	campaigns := NewCampaigns(pool)
	approve := func(texts ...campaign.Text) error {
		draft := testDraft()
		draft.Texts = texts
		_, err := campaigns.Approve(t.Context(), createCampaign(t, campaigns, draft).ID, testUser, campaign.Approval{Version: 1})
		return err
	}
	expectMissing := func(err error, language string) {
		t.Helper()
		if missing, ok := errors.AsType[*campaign.MissingVariantError](err); !ok || !slices.Equal(missing.Languages, []string{language}) {
			t.Errorf("got error %v, want %s without text b", err, language)
		}
		var parts int
		if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM recipient_parts").Scan(&parts); err != nil || parts != 0 {
			t.Errorf("%d parts were kept, error %v", parts, err)
		}
	}
	all := testDraft().Texts
	expectMissing(approve(all[0], all[1], all[2]), "en")
	expectMissing(approve(all[0], all[2], all[3]), "tr")

	// Without any Turk, the main text is still for those who have no text.
	execute(t, pool, "UPDATE customers SET language = 'de' WHERE language = 'tr'")
	expectMissing(approve(all[0], all[2], all[3]), "tr")
	execute(t, pool, "UPDATE channel_consents SET granted = false WHERE customer_id IN (SELECT id FROM customers WHERE language = 'de')")
	if err := approve(all[0], all[2], all[3]); err != nil {
		t.Errorf("nobody gets the Turkish text: got error %v", err)
	}
}
