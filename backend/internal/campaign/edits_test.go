package campaign

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

// editing plays the store, the planner, the writer and the customer database.
type editing struct {
	saved   Campaign
	plan    compose.EditPlan
	written [][]compose.EditedText
	err     error
	stored  []StoredProposal
	asked   []string
}

func (e *editing) Get(context.Context, string) (Campaign, error) { return e.saved, nil }

func (e *editing) SaveProposals(_ context.Context, _ string, _ account.UserID, proposals []StoredProposal) ([]string, error) {
	e.stored = proposals
	var ids []string
	for i := range proposals {
		ids = append(ids, fmt.Sprint("proposal ", i))
	}
	return ids, nil
}

func (e *editing) Plan(context.Context, compose.EditTask) (compose.EditPlan, error) {
	e.asked = append(e.asked, "plan")
	return e.plan, nil
}

func (e *editing) Write(context.Context, compose.EditTask, compose.EditPlan, func(compose.EditProgress) error) ([][]compose.EditedText, error) {
	e.asked = append(e.asked, "write")
	return e.written, e.err
}

func (e *editing) Count(_ context.Context, rule segment.Rule, _ string, _ []string) (segment.Audience, error) {
	e.asked = append(e.asked, "count")
	return segment.Audience{Total: 10 * (1 + len(rule.Conditions))}, nil
}

func (e *editing) Compare(context.Context, segment.Rule, segment.Rule) (joined, left segment.Reach, err error) {
	return segment.Reach{Total: 12}, segment.Reach{Total: 2}, nil
}

func (e *editing) propose(t *testing.T, request EditRequest) ([]Proposal, error) {
	t.Helper()
	ignore := EditEvents{
		OnPlan:     func(compose.EditPlan) error { e.asked = append(e.asked, "shown"); return nil },
		OnProgress: func(compose.EditProgress) error { return nil },
	}
	return NewEditor(e, e, e, e).Propose(t.Context(), "id", "someone", request, ignore)
}

func (e *editing) proposeOne(t *testing.T) Proposal {
	t.Helper()
	proposals, err := e.propose(t, EditRequest{Version: 3, Instruction: "wish"})
	if err != nil || len(proposals) != 1 {
		t.Fatalf("got %d proposals and error %v", len(proposals), err)
	}
	return proposals[0]
}

var (
	inAnkara = segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}}
	inIzmir  = segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"İzmir"}}}}
)

func says(language string, variant content.Variant, sms string) Text {
	return Text{Language: language, Variant: variant, Content: content.Content{SMS: sms, EmailSubject: "Konu", EmailBody: "Metin"}}
}

// editable is a draft in Turkish and English, both as an A/B test.
func editable() Campaign {
	return Campaign{
		ID: "id", Version: 3, Origin: Origin{Brief: "brief", Language: "tr", Unsupported: []segment.Gap{}},
		Draft: Draft{
			Rule: inAnkara, Languages: []string{"tr", "en"}, AngleB: content.Urgency, Instructions: []compose.Instruction{{Text: "old"}},
			Texts: []Text{says("tr", "a", "Selam"), says("tr", "b", "Acele et"), says("en", "a", "Hello"), says("en", "b", "Hurry")},
		},
	}
}

// edit makes a plan whose texts all follow the wish "wish".
func editOf(saved Campaign, texts ...compose.PlannedText) *editing {
	e := &editing{saved: saved, plan: compose.EditPlan{
		Rule: saved.Rule, Languages: saved.Languages, Texts: texts, Alternatives: 1,
		Fulfilled: []string{"wish"}, Unfulfilled: []compose.Unfulfilled{}, Kept: []compose.Instruction{{Text: "wish"}},
	}, written: [][]compose.EditedText{{}}}
	for i := range texts {
		texts[i].Wishes = []compose.WrittenInstruction{{Text: "wish"}}
		e.written[0] = append(e.written[0], writing(texts[i], "new"))
	}
	return e
}

func writing(text compose.PlannedText, sms string) compose.EditedText {
	return compose.EditedText{Language: text.Language, Variant: text.Variant, Draft: compose.ContentDraft{Content: says("", "", sms).Content}}
}

func planned(language string, variant content.Variant, fields ...string) compose.PlannedText {
	return compose.PlannedText{Language: language, Variant: variant, Fields: fields}
}

func translated(language, from string, fields ...string) compose.PlannedText {
	return compose.PlannedText{Language: language, Variant: content.A, Fields: fields, TranslatedFrom: &from}
}

func TestAProposalIsTheWholeDraft(t *testing.T) {
	e := editOf(editable(), planned("tr", "a", "sms"))
	e.plan.Rule = inIzmir
	e.plan.Fulfilled = []string{"to İzmir", "wish"}
	e.plan.Unfulfilled = []compose.Unfulfilled{{Quote: "send it", Reason: compose.NotEditable}}

	got := e.proposeOne(t)
	if got.ID == nil || *got.ID != "proposal 0" || got.Version != 3 || got.Alternative != 1 || got.Instruction != "wish" {
		t.Errorf("got %+v", got)
	}
	want := Changes{Rule: true, Instructions: true, Texts: []TextChange{{"tr", "a", "edited"}}}
	if !reflect.DeepEqual(got.Changes, want) {
		t.Errorf("got the changes %+v", got.Changes)
	}
	if got.Draft.Texts[1].SMS != "Acele et" || got.Draft.AngleB != content.Urgency || got.Draft.Texts[0].SMS != "new" {
		t.Errorf("got the texts %+v", got.Draft.Texts)
	}
	if !slices.Equal(got.Fulfilled, e.plan.Fulfilled) || !reflect.DeepEqual(got.Draft.Instructions, []compose.Instruction{{Text: "old"}, {Text: "wish"}}) {
		t.Errorf("fulfilled %v, instructions %v", got.Fulfilled, got.Draft.Instructions)
	}
	// A shorter text still says what was written for the customers of before.
	if want := []string{"tr.a", "tr.b", "en.a", "en.b"}; !slices.Equal(got.Outdated, want) || !got.Checks[0].Draft.Outdated {
		t.Errorf("got outdated %v, checks %+v", got.Outdated, got.Checks)
	}
	if got.Audience.Joined.Total != 12 || got.Audience.Left.Total != 2 {
		t.Errorf("got the audience %+v", got.Audience)
	}
	stored := e.stored[0]
	if stored.Version != 3 || !reflect.DeepEqual(stored.After.Draft, got.Draft) || !slices.Equal(stored.Unfulfilled, []string{"send it"}) {
		t.Errorf("stored %+v", stored)
	}
	if e.saved.Texts[0].SMS != "Selam" || len(e.saved.Instructions) != 1 {
		t.Error("the saved campaign has changed")
	}
}

func TestAnUnchangedAudienceIsCountedOnce(t *testing.T) {
	e := editOf(editable(), planned("tr", "a", "sms"))
	got := e.proposeOne(t)
	if want := []string{"plan", "shown", "count", "write"}; !slices.Equal(e.asked, want) {
		t.Errorf("asked for %v", e.asked)
	}
	if got.Audience.Before.Total != got.Audience.After.Total || got.Audience.Joined.Total != 0 || len(got.Outdated) != 0 {
		t.Errorf("got %+v, outdated %v", got.Audience, got.Outdated)
	}
}

func TestAWishThatChangedNothingIsNotFulfilled(t *testing.T) {
	e := editOf(editable(), planned("tr", "a", "sms"))
	e.written[0][0].Draft.Content = says("", "", "Selam").Content

	got := e.proposeOne(t)
	if len(got.Fulfilled) != 0 || !slices.Equal(got.Unfulfilled, []compose.Unfulfilled{{Quote: "wish", Reason: compose.NoChange}}) {
		t.Errorf("fulfilled %v, unfulfilled %v", got.Fulfilled, got.Unfulfilled)
	}
	if got.ID != nil || e.stored != nil || len(got.Draft.Instructions) != 1 {
		t.Errorf("got %+v, stored %v", got, e.stored)
	}
}

func TestEveryAlternativeHasItsOwnProposal(t *testing.T) {
	e := editOf(editable(), planned("tr", "a", compose.TextFields...))
	same := writing(e.plan.Texts[0], "Selam")
	e.plan.Alternatives, e.plan.Kept = 3, nil
	e.written = [][]compose.EditedText{e.written[0], {same}, {writing(e.plan.Texts[0], "other")}}

	got, err := e.propose(t, EditRequest{Version: 3})
	if err != nil || len(got) != 3 || len(e.stored) != 2 {
		t.Fatalf("got %d proposals, %d stored, error %v", len(got), len(e.stored), err)
	}
	if *got[0].ID != "proposal 0" || got[1].ID != nil || *got[2].ID != "proposal 1" || got[2].Alternative != 3 {
		t.Errorf("got %+v", got)
	}
}

func TestATranslationIsAsOldAsItsSource(t *testing.T) {
	old := editable()
	old.Texts[0].WrittenFor, old.Texts[0].Edited, old.Texts[2].Edited = &inIzmir, true, true
	tests := map[string]struct {
		saved      Campaign
		text       compose.PlannedText
		outdated   []string
		wantEdited bool
	}{
		"a new text from an old one":      {old, translated("de", "tr", compose.TextFields...), []string{"tr.a", "de.a"}, false},
		"over a text of now":              {old, translated("en", "tr", compose.TextFields...), []string{"tr.a", "en.a"}, false},
		"only one field from an old one":  {old, translated("en", "tr", "sms"), []string{"tr.a", "en.a"}, true},
		"over an old text from a new one": {old, translated("tr", "en", compose.TextFields...), []string{}, false},
		"half an old text from a new one": {old, translated("tr", "en", "sms"), []string{"tr.a"}, true},
		"a new text from one of now":      {editable(), translated("de", "tr", compose.TextFields...), []string{}, false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			e := editOf(test.saved, test.text)
			e.plan.Languages = []string{"tr", "en", "de"}
			got := e.proposeOne(t)
			if !slices.Equal(got.Outdated, test.outdated) {
				t.Errorf("got outdated %v, want %v", got.Outdated, test.outdated)
			}
			text := got.Draft.textsByKey()[textKey{test.text.Language, content.A}]
			if text.Edited != test.wantEdited || text.SMS != "new" {
				t.Errorf("got %+v", text)
			}
		})
	}
}

func TestAnEditedTextBIsCheckedAgainstTheNewTextA(t *testing.T) {
	saved := editable()
	saved.Texts[1].Edited, saved.Texts[3].Edited = true, true

	onlyA := editOf(saved, planned("tr", "a", "sms")).proposeOne(t)
	if !slices.Equal(onlyA.Outdated, []string{"tr.b"}) {
		t.Errorf("only A: got %v", onlyA.Outdated)
	}
	both := editOf(saved, planned("tr", "a", "sms"), planned("tr", "b", "sms")).proposeOne(t)
	if len(both.Outdated) != 0 {
		t.Errorf("A and B: got %v", both.Outdated)
	}
}

func TestANewRuleNeedsTheGapsToBeReadAgain(t *testing.T) {
	saved := editable()
	saved.Unsupported = []segment.Gap{{Quote: "x", Reason: segment.Alternative, ReplacedBy: new(0)}}
	e := editOf(saved, planned("tr", "a", "sms"))
	if got := e.proposeOne(t); !reflect.DeepEqual(got.Unsupported, saved.Unsupported) {
		t.Errorf("same rule: got %+v", got.Unsupported)
	}
	e.plan.Rule = inIzmir
	if got, want := e.proposeOne(t), segment.UncheckGaps(saved.Unsupported); !reflect.DeepEqual(got.Unsupported, want) {
		t.Errorf("new rule: got %+v, want %+v", got.Unsupported, want)
	}
}

func TestNothingIsPaidForWhatCannotBeEdited(t *testing.T) {
	full := editable()
	full.Instructions = make([]compose.Instruction, compose.MaxInstructions)
	approved, declined := editable(), editable()
	approved.ApprovedAt, declined.Declined = new(time.Now()), "fraud"

	for name, test := range map[string]struct {
		saved   Campaign
		version int
		want    error
	}{
		"another version": {editable(), 2, ErrVersionConflict}, "approved": {approved, 3, ErrAlreadyApproved},
		"refused": {declined, 3, compose.ErrRefused}, "too many instructions": {full, 3, ErrTooManyInstructions},
	} {
		e := editOf(test.saved, planned("tr", "a", "sms"))
		if _, err := e.propose(t, EditRequest{Version: test.version}); !errors.Is(err, test.want) || len(e.asked) != 0 {
			t.Errorf("%s: got error %v after %v", name, err, e.asked)
		}
	}

	nearlyFull := editable()
	nearlyFull.Instructions = make([]compose.Instruction, compose.MaxInstructions-1)
	e := editOf(nearlyFull, planned("tr", "a", "sms"))
	e.plan.Kept = []compose.Instruction{{Text: "one"}, {Text: "two"}}
	if _, err := e.propose(t, EditRequest{Version: 3}); !errors.Is(err, ErrTooManyInstructions) || slices.Contains(e.asked, "write") {
		t.Errorf("two more: got error %v after %v", err, e.asked)
	}
}

func TestAFailedTextLeavesNoProposal(t *testing.T) {
	e := editOf(editable(), planned("tr", "a", "sms"))
	e.err = compose.ErrModelUnavailable
	if got, err := e.propose(t, EditRequest{Version: 3}); !errors.Is(err, compose.ErrModelUnavailable) || got != nil || e.stored != nil {
		t.Errorf("got %v, stored %v, error %v", got, e.stored, err)
	}
}

func TestAcceptingSavesWhatWasShown(t *testing.T) {
	store := &fakeStore{saved: editable()}
	store.saved.Rule = segment.Rule{Conditions: []segment.Condition{}}
	after := store.saved.Snapshot()
	after.Instructions = []compose.Instruction{{Text: "old"}, {Text: "new"}}
	after.Texts = []Text{says("tr", "a", "Yeni")}
	store.proposal = &StoredProposal{Version: 3, After: after, Instructed: Instructed{Instruction: "all of it", Unfulfilled: []string{"x"}}}
	service := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"})
	known := KnownRequest{At: new(time.Now())}

	got, err := service.AcceptProposal(t.Context(), "id", "someone", "p", known)
	if err != nil || got.Texts[0].SMS != "Yeni" || len(got.Instructions) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	edit := store.lastEdit
	if edit.Before.Version != 3 || edit.KnownRequest != known || edit.Instructed == nil || edit.Instructed.Instruction != "all of it" {
		t.Errorf("got the edit %+v", edit)
	}
}

func TestWhatIsNotValidAnymoreIsNotAccepted(t *testing.T) {
	var invalid *validation.Error
	for name, test := range map[string]struct {
		change func(*Campaign, *StoredProposal)
		check  func(error) bool
	}{
		"another version": {func(c *Campaign, _ *StoredProposal) { c.Version = 4 }, func(err error) bool { return errors.Is(err, ErrVersionConflict) }},
		"approved":        {func(c *Campaign, _ *StoredProposal) { c.ApprovedAt = new(time.Now()) }, func(err error) bool { return errors.Is(err, ErrAlreadyApproved) }},
		"refused":         {func(c *Campaign, _ *StoredProposal) { c.Declined = "fraud" }, func(err error) bool { return errors.Is(err, compose.ErrRefused) }},
		"a city is gone":  {func(_ *Campaign, p *StoredProposal) { p.After.Rule = unknownCity }, func(err error) bool { return errors.As(err, &invalid) }},
		"a language is gone": {func(_ *Campaign, p *StoredProposal) { p.After.Languages = []string{"tr", "en", "fr"} }, func(err error) bool {
			return errors.Is(err, ErrInvalidContent) && strings.Contains(err.Error(), "fr is not offered")
		}},
		"a text twice": {func(_ *Campaign, p *StoredProposal) { p.After.Texts = append(p.After.Texts, p.After.Texts[0]) }, func(err error) bool { return errors.Is(err, ErrInvalidContent) }},
	} {
		saved := editable()
		saved.Rule = segment.Rule{Conditions: []segment.Condition{}}
		store := &fakeStore{saved: saved, proposal: &StoredProposal{Version: 3, After: saved.Snapshot()}}
		store.proposal.After.Texts = slices.Clone(saved.Texts)
		test.change(&store.saved, store.proposal)
		_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).AcceptProposal(t.Context(), "id", "someone", "p", KnownRequest{})
		if !test.check(err) || store.changes != 0 {
			t.Errorf("%s: got error %v, %d changes", name, err, store.changes)
		}
	}
	store := &fakeStore{saved: editable()}
	if _, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).AcceptProposal(t.Context(), "id", "someone", "p", KnownRequest{}); !errors.Is(err, ErrProposalNotFound) {
		t.Errorf("no proposal: got error %v", err)
	}
}
