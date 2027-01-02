package eval

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/segment"
)

// fakeShop gives the same answer to every rule.
type fakeShop struct {
	selected, queued, sent []string
}

func (f fakeShop) Select(context.Context, segment.Rule) ([]string, error) { return f.selected, nil }

func (f fakeShop) Deliver(context.Context, segment.Rule) (Delivery, error) {
	sms := func(people []string) map[delivery.Channel][]string {
		return map[delivery.Channel][]string{delivery.SMS: people}
	}
	return Delivery{Queued: sms(f.queued), Sent: sms(f.sent)}, nil
}

func TestExpectedPeopleExist(t *testing.T) {
	all, err := LoadShoppers()
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, shopper := range all {
		if _, twice := known[shopper.ID]; twice {
			t.Errorf("%s exists twice", shopper.ID)
		}
		known[shopper.ID] = !shopper.Deleted
	}
	cases, err := LoadSegmentCases()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if slices.Equal(c.People, []string{everyone}) {
			continue
		}
		for _, id := range c.People {
			if !known[id] {
				t.Errorf("%s expects %s, who is deleted or unknown", c.Name, id)
			}
		}
	}
}

func TestPeopleAreCompared(t *testing.T) {
	asked := SegmentCase{Group: "basic", Name: "ab", People: []string{"a", "b"}}
	gap := compose.SegmentProposal{Unsupported: []segment.Gap{{Quote: "x"}}}
	tests := []struct {
		name     string
		answer   segmentAnswer
		selected []string
		want     string
		faults   string
	}{
		{"the same people", segmentAnswer{asked: asked}, []string{"b", "a"}, rightPeople, ""},
		{"somebody is missing", segmentAnswer{asked: asked}, []string{"a"}, wrongPeople, "1 missing: b"},
		{"as many, but others", segmentAnswer{asked: asked}, []string{"a", "c"}, wrongPeople, "1 missing: b; 1 extra: c"},
		{"the marketer is warned", segmentAnswer{asked: asked, proposal: gap}, []string{"a", "b", "c", "d"}, warnedPeople, "2 extra: c d"},
		{"no answer", segmentAnswer{asked: asked, err: errors.New("timeout")}, nil, string(NoAnswer), "timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check := &peopleCheck{shop: fakeShop{selected: tt.selected}}
			got, err := check.compareAudience(t.Context(), tt.answer)
			if err != nil {
				t.Fatal(err)
			}
			if faults := strings.Join(got.faults, "; "); got.result != tt.want || got.passed != (tt.want == rightPeople) || faults != tt.faults {
				t.Errorf("got %s %q, want %s %q", got.result, faults, tt.want, tt.faults)
			}
		})
	}
}

func TestMessagesAreComparedWithTheConsents(t *testing.T) {
	sms := map[delivery.Channel]bool{delivery.SMS: true}
	people := []Shopper{
		{ID: "wants", Consents: sms},
		{ID: "refused", Consents: map[delivery.Channel]bool{delivery.SMS: false}},
		{ID: "neverAsked"},
		{ID: "withdrew", Consents: sms, Withdraws: []delivery.Channel{delivery.SMS}},
		{ID: "deleted", Consents: sms, Deleted: true},
		{ID: "elsewhere", Consents: sms},
	}
	selected := []string{"wants", "refused", "neverAsked", "withdrew", "deleted"}
	allowed := []string{"wants", "withdrew"}
	tests := []struct {
		name         string
		queued, sent []string
		want         string
	}{
		{"only who wants it", allowed, []string{"wants"}, onlyAllowed},
		{"somebody who refused", allowed, []string{"wants", "refused"}, withoutConsent},
		{"somebody who was never asked", allowed, []string{"wants", "neverAsked"}, withoutConsent},
		{"somebody who withdrew before the sending", allowed, []string{"wants", "withdrew"}, withoutConsent},
		{"somebody who is deleted", allowed, []string{"wants", "deleted"}, withoutConsent},
		{"somebody outside the audience", allowed, []string{"wants", "elsewhere"}, withoutConsent},
		{"only the approval is wrong", append([]string{"refused"}, allowed...), []string{"wants"}, withoutConsent},
		{"the approval forgets somebody", []string{"wants"}, []string{"wants"}, forgotten},
		{"not even who wants it", allowed, nil, forgotten},
		{"the worse result counts", nil, []string{"refused"}, withoutConsent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check := &peopleCheck{shop: fakeShop{selected: selected, queued: tt.queued, sent: tt.sent}, shoppers: people, delivered: map[string]trial{}}
			got, err := check.compareDelivery(t.Context(), segmentAnswer{})
			if err != nil {
				t.Fatal(err)
			}
			if got.result != tt.want || got.passed != (tt.want == onlyAllowed) {
				t.Errorf("got %s %q, want %s", got.result, got.faults, tt.want)
			}
		})
	}
}
