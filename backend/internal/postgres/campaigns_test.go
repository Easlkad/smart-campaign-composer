package postgres

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/segment"
)

const unknownID = "00000000-0000-0000-0000-000000000000"

var everyone = campaign.Draft{
	Rule:  segment.Rule{Conditions: []segment.Condition{}},
	Texts: []campaign.Text{turkishText}, Languages: []string{"tr", "en"}, Instructions: []compose.Instruction{},
}

var (
	turkishText = campaign.Text{Language: "tr", Variant: content.A, Content: content.Content{SMS: "Selam {{first_name}}", EmailSubject: "Konu", EmailBody: "Metin"}}
	englishText = campaign.Text{Language: "en", Variant: content.A, Content: content.Content{SMS: "Hi {{first_name}}", EmailSubject: "Subject", EmailBody: "Body"}}
)

func createCampaign(t *testing.T, campaigns *Campaigns, draft campaign.Draft) campaign.Campaign {
	t.Helper()
	created, err := campaigns.Create(t.Context(), testUser, campaign.Origin{Brief: "brief", Language: "tr", Unsupported: []segment.Gap{
		{Quote: "kadın", Reason: segment.NotSelectable, Effect: segment.Wider},
		{Quote: "kitap", Reason: segment.UnknownValue, ReplacedBy: new(0), Effect: segment.Narrower},
	}}, draft)
	if err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	return created
}

// updateCampaign edits the version that somebody has read, like the service does.
func updateCampaign(t *testing.T, campaigns *Campaigns, id string, version int, draft campaign.Draft, unsupported []segment.Gap) (campaign.Campaign, error) {
	t.Helper()
	before, err := campaigns.Get(t.Context(), id)
	if err != nil {
		return campaign.Campaign{}, err
	}
	before.Version = version
	return campaigns.Update(t.Context(), id, testUser, campaign.Edit{Before: before, After: campaign.Snapshot{Draft: draft, Unsupported: unsupported}, KnownRequest: campaign.KnownRequest{At: before.RequestedAt}})
}

func TestCampaignIsReadBackUnchanged(t *testing.T) {
	campaigns := NewCampaigns(newSegmentTestPool(t))
	draft := everyone
	draft.Texts = []campaign.Text{turkishText, englishText} // The main language comes first.
	draft.Texts[0].Edited = true
	draft.Texts[1].WrittenFor = &everyone.Rule
	draft.Texts[1].Recheck = true
	draft.Rule = segment.Rule{Conditions: []segment.Condition{
		segment.City{Cities: []string{"İstanbul"}},
		segment.Orders{Count: segment.AtMost(0), WithinDays: 30},
	}}
	created := createCampaign(t, campaigns, draft)

	got, err := campaigns.Get(t.Context(), created.ID)
	if err != nil {
		t.Fatalf("get campaign: %v", err)
	}
	if !reflect.DeepEqual(got, created) || !reflect.DeepEqual(got.Draft, draft) {
		t.Errorf("got %+v, want %+v", got, created)
	}
	for _, id := range []string{unknownID, "not-a-uuid"} {
		if _, err := campaigns.Get(t.Context(), id); !errors.Is(err, campaign.ErrNotFound) {
			t.Errorf("id %s: got error %v, want %v", id, err, campaign.ErrNotFound)
		}
	}
}

func TestUpdateNeedsTheCurrentVersion(t *testing.T) {
	campaigns := NewCampaigns(newSegmentTestPool(t))
	created := createCampaign(t, campaigns, everyone)
	edited := everyone
	edited.Texts = []campaign.Text{turkishText}
	edited.Texts[0].SMS = "Yeni metin"

	updated, err := updateCampaign(t, campaigns, created.ID, 1, edited, segment.UncheckGaps(created.Unsupported))
	if err != nil {
		t.Fatalf("update campaign: %v", err)
	}
	if updated.Version != 2 || !reflect.DeepEqual(updated.Texts, edited.Texts) {
		t.Errorf("got %+v, want only the new text as version 2", updated)
	}
	if updated.Unsupported[1].Effect != segment.Unchecked {
		t.Errorf("got gaps %+v, want them unchecked", updated.Unsupported)
	}

	if _, err := updateCampaign(t, campaigns, created.ID, 1, everyone, nil); !errors.Is(err, campaign.ErrVersionConflict) {
		t.Errorf("old version: got error %v, want %v", err, campaign.ErrVersionConflict)
	}
	if _, err := campaigns.Approve(t.Context(), created.ID, testUser, campaign.Approval{Version: 1, GapsAccepted: true}); !errors.Is(err, campaign.ErrVersionConflict) {
		t.Errorf("approve old version: got error %v, want %v", err, campaign.ErrVersionConflict)
	}
	if _, err := campaigns.Approve(t.Context(), created.ID, testUser, campaign.Approval{Version: 2, GapsAccepted: true}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := updateCampaign(t, campaigns, created.ID, 2, everyone, nil); !errors.Is(err, campaign.ErrAlreadyApproved) {
		t.Errorf("after the approval: got error %v, want %v", err, campaign.ErrAlreadyApproved)
	}
}

func TestSimultaneousApprovalsQueueEachMessageOnce(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	created := createCampaign(t, campaigns, everyone)

	const requests = 10
	results := make([]campaign.Campaign, requests)
	errs := make([]error, requests)
	var group sync.WaitGroup
	for i := range requests {
		group.Go(func() {
			results[i], errs[i] = campaigns.Approve(t.Context(), created.ID, testUser, campaign.Approval{Version: 1, GapsAccepted: true})
		})
	}
	group.Wait()

	// Ada has two consents, Bora and Derya one each, Cem none.
	want := campaign.MessageCount{SMS: 1, Email: 3}
	for i := range requests {
		if errs[i] != nil {
			t.Fatalf("request %d: %v", i, errs[i])
		}
		if results[i].Messages != want || !results[i].GapsAccepted || !results[i].ApprovedAt.Equal(*results[0].ApprovedAt) {
			t.Errorf("request %d: got %+v approved at %v", i, results[i].Messages, results[i].ApprovedAt)
		}
	}
	prepareAll(t, pool)
	var queued int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM messages").Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued != 4 {
		t.Errorf("got %d messages, want 4", queued)
	}
}

func TestApprovalWithoutRecipientsLeavesTheDraft(t *testing.T) {
	campaigns := NewCampaigns(newSegmentTestPool(t))
	draft := everyone
	draft.Rule = segment.Rule{Conditions: []segment.Condition{segment.Membership{Days: segment.AtLeast(3000)}}}
	created := createCampaign(t, campaigns, draft)

	if _, err := campaigns.Approve(t.Context(), created.ID, testUser, campaign.Approval{Version: 1, GapsAccepted: true}); !errors.Is(err, campaign.ErrNoRecipients) {
		t.Errorf("got error %v, want %v", err, campaign.ErrNoRecipients)
	}
	got, err := campaigns.Get(t.Context(), created.ID)
	if err != nil {
		t.Fatalf("get campaign: %v", err)
	}
	if got.ApprovedAt != nil {
		t.Error("the campaign was approved without recipients")
	}
}

func TestListShowsTheNewestCampaignsFirst(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns, messages := NewCampaigns(pool), NewMessages(pool)
	approveFor(t, pool)
	finish(t, messages, claim(t, messages, delivery.SMS)[0], delivery.Result{Status: delivery.Sent})
	oldest := createCampaign(t, campaigns, campaign.Draft{})
	newest := createCampaign(t, campaigns, campaign.Draft{})

	list, err := campaigns.List(t.Context(), 10)
	if err != nil || len(list) != 3 {
		t.Fatalf("got %+v, error %v, want 3 campaigns", list, err)
	}
	if list[0].ID != newest.ID || list[1].ID != oldest.ID {
		t.Errorf("the drafts are in the wrong order: %+v", list)
	}
	if list[0].ApprovedAt != nil || list[0].Messages != 0 || list[0].Brief != newest.Brief {
		t.Errorf("got draft %+v", list[0])
	}
	if list[0].CreatedBy == nil || list[0].CreatedBy.Name != "Tess Tester" {
		t.Errorf("got creator %+v", list[0].CreatedBy)
	}
	// Ada may get both messages, Bora and Derya only the email.
	if sent := list[2]; sent.ApprovedAt == nil || sent.Messages != 4 || sent.Waiting != 3 || sent.Sent != 1 {
		t.Errorf("got approved campaign %+v", sent)
	}

	execute(t, pool, `UPDATE campaigns SET created_by = NULL`)
	if list, err = campaigns.List(t.Context(), 1); err != nil || list[0].CreatedBy != nil {
		t.Errorf("before there were users: got %+v, error %v", list, err)
	}
	if list, err = campaigns.List(t.Context(), 1); err != nil || len(list) != 1 {
		t.Errorf("got %d campaigns, error %v, want 1", len(list), err)
	}
}

func TestADeclineOutlivesEveryEdit(t *testing.T) {
	campaigns := NewCampaigns(newSegmentTestPool(t))
	created := createCampaign(t, campaigns, everyone)
	for _, reason := range []compose.DeclineReason{"fraud", "other"} {
		if err := campaigns.Decline(t.Context(), created.ID, testUser, reason); err != nil {
			t.Fatalf("decline: %v", err)
		}
	}
	edited, err := updateCampaign(t, campaigns, created.ID, 1, everyone, created.Unsupported)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if edited.Declined != "fraud" {
		t.Errorf("got %q, want the first reason", edited.Declined)
	}

	// The store refuses by itself: the decline may come after the service has looked.
	var declined *compose.DeclinedError
	if _, err := campaigns.Approve(t.Context(), created.ID, testUser, campaign.Approval{Version: edited.Version}); !errors.As(err, &declined) {
		t.Errorf("approve: got error %v", err)
	}
	listed, err := campaigns.List(t.Context(), 1)
	if err != nil || len(listed) != 1 || listed[0].Declined != "fraud" || listed[0].Messages != 0 {
		t.Errorf("got list %+v and error %v", listed, err)
	}
}

func TestAnApprovedCampaignIsNotDeclined(t *testing.T) {
	campaigns := NewCampaigns(newSegmentTestPool(t))
	created := createCampaign(t, campaigns, everyone)
	if _, err := campaigns.Approve(t.Context(), created.ID, testUser, campaign.Approval{Version: 1}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if err := campaigns.Decline(t.Context(), created.ID, testUser, "fraud"); err != nil {
		t.Fatalf("decline: %v", err)
	}
	if got, err := campaigns.Get(t.Context(), created.ID); err != nil || got.Declined != "" {
		t.Errorf("got %+v and error %v", got, err)
	}
	if err := campaigns.Decline(t.Context(), "not-a-uuid", testUser, "fraud"); !errors.Is(err, campaign.ErrNotFound) {
		t.Errorf("unknown campaign: got error %v", err)
	}
}

func TestADeclineSurvivesAnOlderVersion(t *testing.T) {
	const beforeDeclines = 12
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	created := createCampaign(t, campaigns, everyone)
	if err := campaigns.Decline(t.Context(), created.ID, testUser, "fraud"); err != nil {
		t.Fatalf("decline: %v", err)
	}

	migrator := newTestMigrator(t)
	if _, err := migrator.DownTo(t.Context(), beforeDeclines); err != nil {
		t.Fatalf("roll back: %v", err)
	}
	// This is how a version approves that does not know about declines.
	_, err := pool.Exec(t.Context(), "UPDATE campaigns SET approved_at = now() WHERE id = $1", created.ID)
	if err == nil || !strings.Contains(err.Error(), "campaigns_declined_never_approved") {
		t.Errorf("approve with the older version: got error %v", err)
	}
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatalf("migrate again: %v", err)
	}
	got, err := campaigns.Get(t.Context(), created.ID)
	if err != nil || got.Declined != "fraud" || !reflect.DeepEqual(got.Draft, created.Draft) {
		t.Errorf("got %+v and error %v", got, err)
	}
}

func TestTextsOfAnOlderVersionAreKeptApart(t *testing.T) {
	const beforeOrigins = 13
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	draft := everyone
	draft.Texts = []campaign.Text{turkishText}
	draft.Texts[0].WrittenFor = &segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}}
	created := createCampaign(t, campaigns, draft)

	migrator := newTestMigrator(t)
	if _, err := migrator.DownTo(t.Context(), beforeOrigins); err != nil {
		t.Fatalf("roll back: %v", err)
	}
	// This is how a version saves that does not know where texts come from.
	execute(t, pool, `
		INSERT INTO campaign_contents (campaign_id, language, variant, sms, email_subject, email_body)
		SELECT id, 'en', 'a', 'Hi', 'Subject', 'Body' FROM campaigns`)
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatalf("migrate again: %v", err)
	}

	got, err := campaigns.Get(t.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if turkish := got.Texts[0]; !reflect.DeepEqual(turkish, draft.Texts[0]) {
		t.Errorf("the origin was lost: got %+v", turkish)
	}
	if english := got.Texts[1]; english.WrittenFor != nil || !english.Edited {
		t.Errorf("got %+v, want it protected and written for the rule of the campaign", english)
	}
}
