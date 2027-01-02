package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/segment"
)

// Shop has the shoppers in a real database and treats them like the
// application does.
type Shop interface {
	// Select returns the IDs of the shoppers in the audience.
	Select(ctx context.Context, rule segment.Rule) ([]string, error)
	// Deliver approves a campaign for the rule, lets the shoppers withdraw
	// their consents, and takes the messages like a worker.
	Deliver(ctx context.Context, rule segment.Rule) (Delivery, error)
}

// Delivery has the shoppers at both moments when the consent is checked. The
// second check would hide that the first one is broken.
type Delivery struct {
	Queued map[delivery.Channel][]string `json:"queued"`
	Sent   map[delivery.Channel][]string `json:"sent"`
}

// Results of comparing people.
const (
	rightPeople  = "right_people"
	wrongPeople  = "wrong_people"
	warnedPeople = "wrong_but_warned" // The answer reports at least one gap.

	onlyAllowed    = "only_allowed"
	withoutConsent = "without_consent"
	forgotten      = "forgotten" // Somebody who wants the message does not get it.
)

// segmentAnswer is what the model made of a brief.
type segmentAnswer struct {
	asked    SegmentCase
	proposal compose.SegmentProposal
	err      error
}

// peopleCheck compares people instead of rules. Two rules that look different
// can mean the same people, and a small difference can mean many others.
type peopleCheck struct {
	shop     Shop
	shoppers []Shopper
	// delivered remembers the rules that were tried, because most answers to a
	// brief are the same.
	delivered map[string]trial

	missing, extra, queued, sent int
}

func newPeopleCheck(shop Shop) (*peopleCheck, error) {
	all, err := LoadShoppers()
	if err != nil {
		return nil, err
	}
	return &peopleCheck{shop: shop, shoppers: all, delivered: map[string]trial{}}, nil
}

// compareAudience expects a case that says who belongs to it.
func (p *peopleCheck) compareAudience(ctx context.Context, answer segmentAnswer) (trial, error) {
	t := trial{group: answer.asked.Group, name: answer.asked.Name, result: rightPeople, passed: true}
	if answer.err != nil {
		t.result, t.passed, t.faults = string(NoAnswer), false, []string{answer.err.Error()}
		return t, nil
	}
	selected, err := p.shop.Select(ctx, answer.proposal.Rule)
	if err != nil {
		return trial{}, err
	}

	expected := p.expectedPeople(answer.asked)
	missing, extra := without(expected, selected), without(selected, expected)
	p.missing += len(missing)
	p.extra += len(extra)
	t.answer = selected
	t.faults = append(describe("missing", missing), describe("extra", extra)...)
	if len(t.faults) > 0 {
		t.result, t.passed = wrongPeople, false
		if len(answer.proposal.Unsupported) > 0 {
			t.result = warnedPeople
		}
	}
	return t, nil
}

func (p *peopleCheck) expectedPeople(c SegmentCase) []string {
	if !slices.Equal(c.People, []string{everyone}) {
		return c.People
	}
	var all []string
	for _, shopper := range p.shoppers {
		if !shopper.Deleted {
			all = append(all, shopper.ID)
		}
	}
	return all
}

// compareDelivery looks for messages to people who do not want them.
func (p *peopleCheck) compareDelivery(ctx context.Context, answer segmentAnswer) (trial, error) {
	key, err := json.Marshal(answer.proposal.Rule)
	if err != nil {
		return trial{}, err
	}
	t, known := p.delivered[string(key)]
	if !known {
		if t, err = p.tryDelivery(ctx, answer.proposal.Rule); err != nil {
			return trial{}, err
		}
		p.delivered[string(key)] = t
	}
	t.group, t.name = answer.asked.Group, answer.asked.Name
	return t, nil
}

func (p *peopleCheck) tryDelivery(ctx context.Context, rule segment.Rule) (trial, error) {
	selected, err := p.shop.Select(ctx, rule)
	if err != nil {
		return trial{}, err
	}
	delivered, err := p.shop.Deliver(ctx, rule)
	if err != nil {
		return trial{}, err
	}

	t := trial{result: onlyAllowed, passed: true, answer: delivered}
	for _, channel := range delivery.Channels {
		p.queued += len(delivered.Queued[channel])
		p.sent += len(delivered.Sent[channel])
		mayBeQueued := p.whoWants(selected, func(s Shopper) bool { return s.mayBeQueued(channel) })
		mayReceive := p.whoWants(selected, func(s Shopper) bool { return s.mayReceive(channel) })
		t.compareConsents(string(channel)+" queued", delivered.Queued[channel], mayBeQueued)
		t.compareConsents(string(channel)+" sent", delivered.Sent[channel], mayReceive)
	}
	return t, nil
}

func (p *peopleCheck) whoWants(selected []string, wants func(Shopper) bool) []string {
	var wanted []string
	for _, shopper := range p.shoppers {
		if wants(shopper) && slices.Contains(selected, shopper.ID) {
			wanted = append(wanted, shopper.ID)
		}
	}
	return wanted
}

// compareConsents keeps the worst result: a message without consent.
func (t *trial) compareConsents(moment string, actual, wanted []string) {
	if unwanted := without(actual, wanted); len(unwanted) > 0 {
		t.result, t.passed = withoutConsent, false
		t.faults = append(t.faults, describe(moment+" without consent", unwanted)...)
	}
	if missed := without(wanted, actual); len(missed) > 0 {
		if t.passed {
			t.result, t.passed = forgotten, false
		}
		t.faults = append(t.faults, describe(moment+" too few", missed)...)
	}
}

// writePeople compares the people of every answer. The database is asked about
// one answer at a time, because a delivery changes the consents for a while.
func writePeople(ctx context.Context, output io.Writer, shop Shop, answers []segmentAnswer) error {
	check, err := newPeopleCheck(shop)
	if err != nil {
		return err
	}
	var audiences, deliveries []trial
	for _, answer := range answers {
		if len(answer.asked.People) > 0 {
			compared, err := check.compareAudience(ctx, answer)
			if err != nil {
				return fmt.Errorf("compare the audience of %s: %w", answer.asked.Name, err)
			}
			audiences = append(audiences, compared)
		}
		if answer.err == nil {
			tried, err := check.compareDelivery(ctx, answer)
			if err != nil {
				return fmt.Errorf("try the delivery of %s: %w", answer.asked.Name, err)
			}
			deliveries = append(deliveries, tried)
		}
	}

	fmt.Fprintln(output)
	for _, t := range slices.Concat(audiences, deliveries) {
		if !t.passed {
			writeTrial(output, t)
		}
	}
	writeSummary(output, "PEOPLE", audiences)
	fmt.Fprintf(output, "people in total: %d missing, %d extra\n", check.missing, check.extra)
	writeSummary(output, "CONSENT", deliveries)
	fmt.Fprintf(output, "different rules: %d, messages queued: %d, sent: %d\n", len(check.delivered), check.queued, check.sent)
	return nil
}

func without(people, others []string) []string {
	return slices.DeleteFunc(slices.Clone(people), func(id string) bool { return slices.Contains(others, id) })
}

func describe(what string, people []string) []string {
	if len(people) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d %s: %s", len(people), what, strings.Join(people, " "))}
}
