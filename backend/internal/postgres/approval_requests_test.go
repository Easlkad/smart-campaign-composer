package postgres

import (
	"errors"
	"sync"
	"testing"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/segment"
)

var inAdana = campaign.Draft{
	Rule:  segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Adana"}}}},
	Texts: []campaign.Text{turkishText},
}

func TestAnEditEndsTheRequest(t *testing.T) {
	pool := newTestPool(t)
	campaigns := NewCampaigns(pool)
	created := createCampaign(t, campaigns, everyone)

	first, err := campaigns.RequestApproval(t.Context(), created.ID, testUser, 1)
	if err != nil || first.RequestedAt == nil || first.RequestedBy == nil || first.RequestedBy.Name != "Tess Tester" {
		t.Fatalf("got request %+v, error %v", first.ApprovalRequest, err)
	}
	again, err := campaigns.RequestApproval(t.Context(), created.ID, testUser, 1)
	if err != nil || !again.RequestedAt.Equal(*first.RequestedAt) {
		t.Errorf("the second request moved the time to %v, error %v", again.RequestedAt, err)
	}

	unaware := campaign.Edit{Before: created, After: campaign.Snapshot{Draft: inAdana, Unsupported: []segment.Gap{}}}
	if _, err := campaigns.Update(t.Context(), created.ID, testUser, unaware); !errors.Is(err, campaign.ErrRequestChanged) {
		t.Errorf("an edit by somebody who has not seen the request: got error %v", err)
	}
	if kept := requestOf(t, campaigns, created.ID); kept.At == nil || !kept.At.Equal(*first.RequestedAt) {
		t.Errorf("the refused edit has changed the request to %v", kept.At)
	}
	edited, err := updateCampaign(t, campaigns, created.ID, 1, inAdana, []segment.Gap{})
	if err != nil || edited.RequestedAt != nil || edited.RequestedBy != nil {
		t.Errorf("after the edit: got request %+v, error %v", edited.ApprovalRequest, err)
	}
	if _, err := campaigns.RequestApproval(t.Context(), created.ID, testUser, 1); !errors.Is(err, campaign.ErrVersionConflict) {
		t.Errorf("request for the old version: got error %v", err)
	}
	if got, err := campaigns.RequestApproval(t.Context(), created.ID, testUser, 2); err != nil || got.RequestedAt == nil {
		t.Errorf("request for the new version: got %+v, error %v", got.ApprovalRequest, err)
	}
}

func TestTheListKeepsOldRequests(t *testing.T) {
	pool := newTestPool(t)
	campaigns := NewCampaigns(pool)
	var ids []string
	for range 4 {
		ids = append(ids, createCampaign(t, campaigns, everyone).ID)
	}
	for _, id := range ids[:3] {
		if _, err := campaigns.RequestApproval(t.Context(), id, testUser, 1); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(name string, want ...string) {
		t.Helper()
		list, err := campaigns.List(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, line := range list {
			got = append(got, line.ID)
		}
		if len(got) != len(want) || got[0] != want[0] || got[len(got)-1] != want[len(want)-1] {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	expect("the newest and the oldest request", ids[3], ids[0])
	if _, err := updateCampaign(t, campaigns, ids[0], 1, inAdana, []segment.Gap{}); err != nil {
		t.Fatal(err)
	}
	expect("the first was edited", ids[3], ids[1])
	if err := campaigns.Decline(t.Context(), ids[1], testUser, "fraud"); err != nil {
		t.Fatal(err)
	}
	expect("the second was declined", ids[3], ids[2])
	execute(t, pool, "UPDATE campaigns SET approved_at = now() WHERE id = '"+ids[2]+"'")
	expect("the third was approved", ids[3])
}

// Whatever comes first, nobody finds a request for texts they did not see, and
// no request disappears that the editor did not see.
func TestARequestMeetsAnEdit(t *testing.T) {
	pool := newTestPool(t)
	campaigns := NewCampaigns(pool)
	for range 30 {
		id := createCampaign(t, campaigns, everyone).ID
		var refused bool
		var group sync.WaitGroup
		group.Go(func() {
			if _, err := campaigns.RequestApproval(t.Context(), id, testUser, 1); err != nil && !errors.Is(err, campaign.ErrVersionConflict) {
				t.Error(err)
			}
		})
		group.Go(func() {
			_, err := updateCampaign(t, campaigns, id, 1, inAdana, []segment.Gap{})
			if refused = errors.Is(err, campaign.ErrRequestChanged); err != nil && !refused {
				t.Error(err)
			}
		})
		group.Wait()
		got, err := campaigns.Get(t.Context(), id)
		if edited := got.Version == 2; err != nil || edited == refused || edited != (got.RequestedAt == nil) {
			t.Fatalf("refused %t: got version %d, request %v, error %v", refused, got.Version, got.RequestedAt, err)
		}
	}
}
