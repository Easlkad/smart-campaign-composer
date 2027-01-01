package postgres

import (
	"errors"
	"reflect"
	"sync"
	"testing"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/segment"
)

const unknownID = "00000000-0000-0000-0000-000000000000"

var everyone = campaign.Draft{
	Rule:  segment.Rule{Conditions: []segment.Condition{}},
	Texts: []content.Text{turkishText},
}

var (
	turkishText = content.Text{Language: "tr", Variant: content.A, Content: content.Content{SMS: "Selam {{first_name}}", EmailSubject: "Konu", EmailBody: "Metin"}}
	englishText = content.Text{Language: "en", Variant: content.A, Content: content.Content{SMS: "Hi {{first_name}}", EmailSubject: "Subject", EmailBody: "Body"}}
)

func createCampaign(t *testing.T, campaigns *Campaigns, draft campaign.Draft) campaign.Campaign {
	t.Helper()
	created, err := campaigns.Create(t.Context(), campaign.Origin{Brief: "brief", Language: "tr", Unsupported: []segment.Gap{
		{Quote: "kadın", Reason: segment.NotSelectable, Effect: segment.Wider},
		{Quote: "kitap", Reason: segment.UnknownValue, ReplacedBy: new(0), Effect: segment.Narrower},
	}}, draft)
	if err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	return created
}

func TestCampaignIsReadBackUnchanged(t *testing.T) {
	campaigns := NewCampaigns(newSegmentTestPool(t))
	draft := everyone
	draft.Texts = []content.Text{turkishText, englishText} // The main language comes first.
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
	edited.Texts = []content.Text{turkishText}
	edited.Texts[0].SMS = "Yeni metin"

	updated, err := campaigns.Update(t.Context(), created.ID, 1, edited, segment.UncheckGaps(created.Unsupported))
	if err != nil {
		t.Fatalf("update campaign: %v", err)
	}
	if updated.Version != 2 || !reflect.DeepEqual(updated.Texts, edited.Texts) {
		t.Errorf("got %+v, want only the new text as version 2", updated)
	}
	if updated.Unsupported[1].Effect != segment.Unchecked {
		t.Errorf("got gaps %+v, want them unchecked", updated.Unsupported)
	}

	if _, err := campaigns.Update(t.Context(), created.ID, 1, everyone, nil); !errors.Is(err, campaign.ErrVersionConflict) {
		t.Errorf("old version: got error %v, want %v", err, campaign.ErrVersionConflict)
	}
	if _, err := campaigns.Approve(t.Context(), created.ID, campaign.Approval{Version: 1, GapsAccepted: true}); !errors.Is(err, campaign.ErrVersionConflict) {
		t.Errorf("approve old version: got error %v, want %v", err, campaign.ErrVersionConflict)
	}
	if _, err := campaigns.Approve(t.Context(), created.ID, campaign.Approval{Version: 2, GapsAccepted: true}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := campaigns.Update(t.Context(), created.ID, 2, everyone, nil); !errors.Is(err, campaign.ErrAlreadyApproved) {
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
			results[i], errs[i] = campaigns.Approve(t.Context(), created.ID, campaign.Approval{Version: 1, GapsAccepted: true})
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

	if _, err := campaigns.Approve(t.Context(), created.ID, campaign.Approval{Version: 1, GapsAccepted: true}); !errors.Is(err, campaign.ErrNoRecipients) {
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
	// Ada may get both messages, Bora and Derya only the email.
	if sent := list[2]; sent.ApprovedAt == nil || sent.Messages != 4 || sent.Waiting != 3 || sent.Sent != 1 {
		t.Errorf("got approved campaign %+v", sent)
	}

	if list, err = campaigns.List(t.Context(), 1); err != nil || len(list) != 1 {
		t.Errorf("got %d campaigns, error %v, want 1", len(list), err)
	}
}
