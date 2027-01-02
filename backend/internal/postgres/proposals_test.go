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
	"smart-campaign-composer/internal/segment"
)

func proposalFor(saved campaign.Campaign, sms string) campaign.StoredProposal {
	after := saved.Snapshot()
	after.Texts = []campaign.Text{turkishText}
	after.Texts[0].SMS = sms
	after.Instructions = []compose.Instruction{{Text: sms, Scope: &compose.Scope{Languages: []string{"tr"}}}}
	return campaign.StoredProposal{Version: saved.Version, After: after, Instructed: campaign.Instructed{Instruction: "do " + sms, Unfulfilled: []string{"send it"}}}
}

func saveProposals(t *testing.T, campaigns *Campaigns, saved campaign.Campaign, proposals ...campaign.StoredProposal) []string {
	t.Helper()
	ids, err := campaigns.SaveProposals(t.Context(), saved.ID, testUser, proposals)
	if err != nil {
		t.Fatalf("save proposals: %v", err)
	}
	return ids
}

func TestAProposalIsKeptForAWhile(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	first, other := createCampaign(t, campaigns, everyone), createCampaign(t, campaigns, everyone)
	one, two := proposalFor(first, "bir"), proposalFor(first, "iki")
	ids := saveProposals(t, campaigns, first, one, two)

	got, err := campaigns.Proposal(t.Context(), first.ID, ids[1])
	if err != nil || got.Version != 1 || !reflect.DeepEqual(got.Instructed, two.Instructed) || !reflect.DeepEqual(got.After.Instructions, two.After.Instructions) || got.After.Texts[0].SMS != "iki" {
		t.Errorf("got %+v, %v", got, err)
	}
	expectMissing := func(name, campaignID, id string) {
		t.Helper()
		if _, err := campaigns.Proposal(t.Context(), campaignID, id); !errors.Is(err, campaign.ErrProposalNotFound) {
			t.Errorf("%s: got error %v", name, err)
		}
	}
	expectMissing("of another campaign", other.ID, ids[0])
	expectMissing("no ID at all", first.ID, "x")

	execute(t, pool, `UPDATE campaign_proposals SET created_at = now() - interval '61 minutes' WHERE id = '`+ids[0]+`'`)
	expectMissing("too old", first.ID, ids[0])
	saveProposals(t, campaigns, other, proposalFor(other, "üç"))
	var left int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM campaign_proposals`).Scan(&left); err != nil || left != 2 {
		t.Errorf("%d proposals are left, %v", left, err)
	}
}

func TestOneProposalIsAcceptedOnce(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	saved := createCampaign(t, campaigns, everyone)
	ids := saveProposals(t, campaigns, saved, proposalFor(saved, "bir"), proposalFor(saved, "iki"))
	service := campaign.NewService(campaigns, NewSegments(pool), nil, content.Languages{"tr", "en"})

	const people = 8
	errs := make([]error, people)
	var accepting sync.WaitGroup
	for i := range people {
		accepting.Go(func() {
			_, errs[i] = service.AcceptProposal(t.Context(), saved.ID, testUser, ids[i%2], campaign.KnownRequest{})
		})
	}
	accepting.Wait()
	accepted := 0
	for _, err := range errs {
		switch {
		case err == nil:
			accepted++
		case !errors.Is(err, campaign.ErrVersionConflict):
			t.Errorf("got error %v", err)
		}
	}
	if accepted != 1 {
		t.Errorf("%d people have accepted", accepted)
	}
	got, err := campaigns.Get(t.Context(), saved.ID)
	if err != nil || got.Version != 2 || len(got.Instructions) != 1 || got.Instructions[0].Text != got.Texts[0].SMS {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestTheHistoryTellsWhatWasInstructed(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	service := campaign.NewService(campaigns, NewSegments(pool), nil, content.Languages{"tr", "en"})
	saved := createCampaign(t, campaigns, everyone)
	id := saveProposals(t, campaigns, saved, proposalFor(saved, "kısa"))[0]
	requested, err := campaigns.RequestApproval(t.Context(), saved.ID, testUser, 1)
	if err != nil {
		t.Fatal(err)
	}

	// Somebody has asked for the approval after the person has last looked.
	if _, err := service.AcceptProposal(t.Context(), saved.ID, testUser, id, campaign.KnownRequest{}); !errors.Is(err, campaign.ErrRequestChanged) {
		t.Errorf("unseen request: got error %v", err)
	}
	accepted, err := service.AcceptProposal(t.Context(), saved.ID, testUser, id, campaign.KnownRequest{At: requested.RequestedAt})
	if err != nil {
		t.Fatal(err)
	}
	edit(t, campaigns, testUser, accepted, saying("elle"), 0)

	history := readHistory(t, pool, saved.ID, campaign.HistoryRequest{}, 10)
	expectStory(t, history, "1 created v1 tester", "2 approval_requested v1 tester", "3 request_ended v1 tester",
		`4 instructed v2 tester {"scope": null, "instruction": "do kısa", "unfulfilled": ["send it"]}`, "5 edited v3 tester")
	if changes := history.Events[1].Changes; changes == nil || !changes.Instructions || len(changes.Texts) == 0 {
		t.Errorf("got the changes %+v", changes)
	}
}

func TestTheHistorySurvivesAnOlderRelease(t *testing.T) {
	pool := newSegmentTestPool(t)
	campaigns := NewCampaigns(pool)
	saved := createCampaign(t, campaigns, everyone)
	proposal := proposalFor(saved, "kısa")
	if _, err := campaigns.Update(t.Context(), saved.ID, testUser, campaign.Edit{Before: saved, After: proposal.After, Instructed: &proposal.Instructed}); err != nil {
		t.Fatal(err)
	}
	migrator := newTestMigrator(t)
	if _, err := migrator.DownTo(t.Context(), 29); err != nil {
		t.Fatalf("go back: %v", err)
	}
	if got := len(readHistory(t, pool, saved.ID, campaign.HistoryRequest{}, 10).Events); got != 2 {
		t.Errorf("got %d events", got)
	}
	if _, err := migrator.Up(t.Context()); err != nil {
		t.Fatalf("go forward again: %v", err)
	}
	_, err := pool.Exec(t.Context(), `INSERT INTO campaign_events (campaign_id, number, group_start, version, kind) VALUES ($1, 9, 9, 9, 'instructed')`, saved.ID)
	if err == nil || !strings.Contains(err.Error(), "instructed_check") {
		t.Errorf("an event without its draft: got error %v", err)
	}
}

func TestTheDifferenceBetweenTwoAudiences(t *testing.T) {
	segments := NewSegments(newSegmentTestPool(t))
	everybody := segment.Rule{Conditions: []segment.Condition{}}
	rules := []segment.Rule{everybody}
	for _, city := range []string{"İstanbul", "Ankara", "İzmir"} {
		rules = append(rules, segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{city}}}})
	}
	rules = append(rules, segment.Rule{Conditions: []segment.Condition{}, AnyOf: []segment.Group{
		{Conditions: rules[1].Conditions}, {Conditions: []segment.Condition{segment.Orders{Count: segment.Range{Min: new(int64(1))}, WithinDays: 60}}},
	}})
	selected := func(rule segment.Rule) map[string]bool {
		ids, err := segments.ListCustomers(t.Context(), rule)
		if err != nil {
			t.Fatal(err)
		}
		all := map[string]bool{}
		for _, id := range ids {
			all[id] = true
		}
		return all
	}
	differences := 0
	for _, before := range rules {
		for _, after := range rules {
			joined, left, err := segments.CountDifference(t.Context(), before, after)
			if err != nil {
				t.Fatal(err)
			}
			old, changed := selected(before), selected(after)
			want := func(in, notIn map[string]bool) (count int) {
				for id := range in {
					if !notIn[id] {
						count++
					}
				}
				return count
			}
			if joined.Total != want(changed, old) || left.Total != want(old, changed) {
				t.Errorf("from %+v to %+v: %+v joined, %+v left", before, after, joined, left)
			}
			was, _ := segments.CountAudience(t.Context(), before)
			is, _ := segments.CountAudience(t.Context(), after)
			if is.SMS-was.SMS != joined.SMS-left.SMS || is.Email-was.Email != joined.Email-left.Email {
				t.Errorf("from %+v to %+v: the channels do not add up: %+v joined, %+v left", before, after, joined, left)
			}
			differences += joined.Total
		}
	}
	if differences == 0 {
		t.Error("the customers of the test make no difference")
	}
}
