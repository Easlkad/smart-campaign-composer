package campaign

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

// fakeStore holds one campaign and counts the changes.
type fakeStore struct {
	proposal  *StoredProposal
	saved     Campaign
	changes   int
	revisions map[int]Snapshot
	lastEdit  Edit
}

func (s *fakeStore) Create(_ context.Context, _ account.UserID, origin Origin, draft Draft) (Campaign, error) {
	s.changes++
	return Campaign{Origin: origin, Draft: draft, Version: 1}, nil
}

// Get fills in the languages like the real store.
func (s *fakeStore) Get(context.Context, string) (Campaign, error) {
	s.saved.FillMissing(s.saved.Language)
	return s.saved, nil
}

func (*fakeStore) Decline(context.Context, string, account.UserID, compose.DeclineReason) error {
	return nil
}

func (*fakeStore) History(context.Context, string, HistoryRequest, int) (History, error) {
	return History{}, nil
}

func (s *fakeStore) Revision(_ context.Context, _ string, version int) (Revision, error) {
	if old, ok := s.revisions[version]; ok {
		old.FillMissing(s.saved.Language)
		return Revision{Version: version, Snapshot: old}, nil
	}
	return Revision{}, ErrRevisionNotFound
}

func (s *fakeStore) Proposal(context.Context, string, string) (StoredProposal, error) {
	if s.proposal == nil {
		return StoredProposal{}, ErrProposalNotFound
	}
	return *s.proposal, nil
}

func (*fakeStore) Stop(context.Context, string, account.UserID) (Campaign, error) {
	return Campaign{}, nil
}

func (s *fakeStore) List(context.Context, int) ([]Summary, error) { return nil, nil }

func (*fakeStore) Search(context.Context, Search, int, int) (Page, error) { return Page{}, nil }

func (*fakeStore) Creators(context.Context) ([]Person, error) { return nil, nil }

func (*fakeStore) CountVariants(context.Context, Campaign) (VariantCounts, error) {
	return VariantCounts{}, nil
}

func (s *fakeStore) Update(_ context.Context, _ string, _ account.UserID, edit Edit) (Campaign, error) {
	s.changes++
	s.lastEdit = edit
	s.saved.Draft, s.saved.Unsupported = edit.After.Draft, edit.After.Unsupported
	return s.saved, nil
}

func (s *fakeStore) RequestApproval(context.Context, string, account.UserID, int) (Campaign, error) {
	s.changes++
	return s.saved, nil
}

func (s *fakeStore) Approve(context.Context, string, account.UserID, Approval) (Campaign, error) {
	s.changes++
	return s.saved, nil
}

// fakeAudience has one recipient for each of its languages, and one Turk who
// may not be contacted. Without languages everybody speaks Turkish.
type fakeAudience struct{ languages []string }

func (a fakeAudience) CountAudience(context.Context, segment.Rule) (segment.Audience, error) {
	audience := segment.Audience{Languages: []segment.LanguageAudience{{Language: "tr", Total: 1}}}
	for _, language := range a.languages {
		audience.Languages = append(audience.Languages, segment.LanguageAudience{Language: language, Total: 1, SMS: 1})
	}
	return audience, nil
}

func (fakeAudience) Vocabulary(context.Context) (segment.Vocabulary, error) {
	return segment.Vocabulary{Cities: []string{"Ankara"}}, nil
}

func (fakeAudience) LongestValues(context.Context, segment.Rule) (content.Recipient, error) {
	return content.Recipient{FirstName: "Abdurrahman"}, nil
}

var (
	someone      = account.User{ID: "someone", Username: "someone", Role: account.Approver}
	bySomeone    = &Person{Username: "someone"}
	validContent = content.Content{SMS: "Merhaba {{first_name}}", EmailSubject: "Konu", EmailBody: "Metin"}
	validTexts   = []Text{{Language: "tr", Variant: content.A, Content: validContent}}
	unknownCity  = segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Atlantis"}}}}
)

func TestDraftsMayHaveProblemsInTheirContent(t *testing.T) {
	store := &fakeStore{}

	got, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Create(t.Context(), "someone", Origin{Brief: " brief ", Language: "tr"}, Draft{Texts: []Text{{Language: "en", Variant: content.A}}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Brief != "brief" {
		t.Errorf("got brief %q, want it trimmed", got.Brief)
	}
}

func TestInvalidDraftsAreNotSaved(t *testing.T) {
	store := &fakeStore{saved: Campaign{Origin: Origin{Language: "tr"}}}
	service := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"})
	var invalidRule *validation.Error

	if _, err := service.Create(t.Context(), "someone", Origin{Brief: " ", Language: "tr"}, Draft{}); !errors.Is(err, compose.ErrInvalidBrief) {
		t.Errorf("blank brief: got error %v", err)
	}
	if _, err := service.Create(t.Context(), "someone", Origin{Brief: "brief", Language: "tr"}, Draft{Rule: unknownCity}); !errors.As(err, &invalidRule) {
		t.Errorf("create with an unknown city: got error %v", err)
	}
	if _, err := service.Update(t.Context(), "id", "", 1, KnownRequest{}, Draft{Rule: unknownCity}); !errors.As(err, &invalidRule) {
		t.Errorf("update with an unknown city: got error %v", err)
	}
	missingCondition := Origin{Brief: "brief", Language: "tr", Unsupported: []segment.Gap{{Quote: "x", Reason: segment.Alternative, ReplacedBy: new(5)}}}
	if _, err := service.Create(t.Context(), "someone", missingCondition, Draft{}); !errors.As(err, &invalidRule) {
		t.Errorf("create with an invalid gap: got error %v", err)
	}
	if _, err := service.Create(t.Context(), "someone", Origin{Brief: "brief", Language: "Turkish"}, Draft{}); !errors.Is(err, compose.ErrInvalidLanguage) {
		t.Errorf("create without a language code: got error %v", err)
	}
	for name, languages := range map[string][]string{"a language nobody writes": {"tr", "fr"}, "a language twice": {"tr", "tr"}} {
		var texts []Text
		for _, language := range languages {
			texts = append(texts, Text{Language: language, Variant: content.A})
		}
		if _, err := service.Create(t.Context(), "someone", Origin{Brief: "brief", Language: "tr"}, Draft{Texts: texts}); !errors.Is(err, ErrInvalidContent) {
			t.Errorf("%s: got error %v", name, err)
		}
		if _, err := service.Update(t.Context(), "id", "", 1, KnownRequest{}, Draft{Texts: texts}); !errors.Is(err, ErrInvalidContent) {
			t.Errorf("update with %s: got error %v", name, err)
		}
	}
	if store.changes != 0 {
		t.Errorf("got %d changes, want none", store.changes)
	}
}

func TestEditingTheRuleUnchecksItsGaps(t *testing.T) {
	ankara := func() segment.Rule {
		return segment.Rule{Conditions: []segment.Condition{
			segment.City{Cities: []string{"Ankara"}}, segment.Membership{Days: segment.AtLeast(30)},
		}}
	}
	shorter := segment.Rule{Conditions: ankara().Conditions[:1]}
	gap := segment.Gap{Quote: "kitap", Reason: segment.UnknownValue, ReplacedBy: new(1), Effect: segment.Wider}

	for name, tt := range map[string]struct {
		rule segment.Rule
		want segment.GapEffect
	}{
		"only the texts": {ankara(), segment.Wider},
		"the rule":       {shorter, segment.Unchecked},
	} {
		store := &fakeStore{saved: Campaign{Version: 1, Origin: Origin{Language: "tr", Unsupported: []segment.Gap{gap}}, Draft: Draft{Rule: ankara()}}}
		got, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Update(t.Context(), "id", "", 1, KnownRequest{}, Draft{Rule: tt.rule, Texts: validTexts})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if effect := got.Unsupported[0].Effect; effect != tt.want {
			t.Errorf("%s: got effect %s, want %s", name, effect, tt.want)
		}
	}
}

func TestApprove(t *testing.T) {
	approvedAt := time.Now()
	// 153 characters for "Can", but 161 for "Abdurrahman".
	tooLong := []Text{validTexts[0], {Language: "en", Variant: content.A, Content: content.Content{
		SMS: strings.Repeat("a", 150) + "{{first_name}}", EmailSubject: "Konu", EmailBody: "Metin",
	}}}

	withGap := Origin{Unsupported: []segment.Gap{{Quote: "kadın", Reason: segment.NotSelectable}}}
	withWish := Origin{Unsupported: []segment.Gap{{Quote: "İngilizce olsun", Reason: segment.MessageLanguage}}}
	cityDraft := Draft{
		Rule:  segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}},
		Texts: validTexts,
	}

	tests := []struct {
		name         string
		saved        Campaign
		gapsAccepted bool
		wantErr      error
		wantChanges  int
	}{
		{"a valid draft", Campaign{Version: 3, Draft: Draft{Texts: validTexts}}, false, nil, 1},
		{"an older version", Campaign{Version: 4, Draft: Draft{Texts: validTexts}}, false, ErrVersionConflict, 0},
		{"a text that is too long for somebody", Campaign{Version: 3, Draft: Draft{Texts: tooLong}}, false, ErrInvalidContent, 0},
		{"everyone by accident", Campaign{Version: 3, Origin: withGap, Draft: Draft{Texts: validTexts}}, true, ErrUnclearSegment, 0},
		{"a wish for a language, not accepted", Campaign{Version: 3, Origin: withWish, Draft: Draft{Texts: validTexts}}, false, ErrGapsNotAccepted, 0},
		{"a wish for a language, accepted", Campaign{Version: 3, Origin: withWish, Draft: Draft{Texts: validTexts}}, true, nil, 1},
		{"a gap that was not accepted", Campaign{Version: 3, Origin: withGap, Draft: cityDraft}, false, ErrGapsNotAccepted, 0},
		{"a gap that was accepted", Campaign{Version: 3, Origin: withGap, Draft: cityDraft}, true, nil, 1},
		{"the same version again", Campaign{Version: 3, ApprovedAt: &approvedAt}, false, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.saved.Language, tt.saved.CreatedBy = "tr", bySomeone
			store := &fakeStore{saved: tt.saved}
			_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Approve(t.Context(), "id", someone, Approval{Version: 3, GapsAccepted: tt.gapsAccepted, EveryoneAccepted: true})
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
			if store.changes != tt.wantChanges {
				t.Errorf("got %d changes, want %d", store.changes, tt.wantChanges)
			}
		})
	}
}

func TestADeclinedCampaignIsNeverApproved(t *testing.T) {
	store := &fakeStore{saved: Campaign{Origin: Origin{Language: "tr"}, Draft: Draft{Texts: validTexts}, Version: 1, Declined: "fraud"}}
	everythingAccepted := Approval{Version: 1, GapsAccepted: true, EveryoneAccepted: true, FallbacksAccepted: []string{"en"}}

	_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Approve(t.Context(), "id", someone, everythingAccepted)
	var declined *compose.DeclinedError
	if !errors.As(err, &declined) || declined.Reason != "fraud" {
		t.Errorf("got error %v, want the reason", err)
	}
	if store.changes != 0 {
		t.Error("the campaign was approved")
	}
}

// farAwayName has a long name outside of every audience with a condition.
type farAwayName struct{ fakeAudience }

func (farAwayName) LongestValues(_ context.Context, rule segment.Rule) (content.Recipient, error) {
	if len(rule.Conditions) == 0 {
		return content.Recipient{FirstName: "Abdurrahman"}, nil
	}
	return content.Recipient{FirstName: "Can"}, nil
}

func TestANameOutsideTheAudienceDoesNotStopAnApproval(t *testing.T) {
	// 153 characters for "Can", but 161 for "Abdurrahman".
	texts := []Text{{Language: "tr", Variant: content.A, Content: content.Content{
		SMS: strings.Repeat("a", 150) + "{{first_name}}", EmailSubject: "Konu", EmailBody: "Metin",
	}}}
	ankara := segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}}
	for _, tt := range []struct {
		name string
		rule segment.Rule
		want error
	}{{"ankara", ankara, nil}, {"everybody", segment.Rule{}, ErrInvalidContent}} {
		store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: bySomeone, Draft: Draft{Rule: tt.rule, Texts: texts}}}
		_, err := NewService(store, farAwayName{}, nil, content.Languages{"tr", "en"}).Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: true})
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: got error %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestOnlyRequestedWorkOfOthersIsApproved(t *testing.T) {
	requested := ApprovalRequest{RequestedAt: new(time.Now()), RequestedBy: &Person{Username: "another"}}
	for _, tt := range []struct {
		name    string
		creator *Person
		request ApprovalRequest
		want    error
	}{
		{"their own", bySomeone, ApprovalRequest{}, nil},
		{"of somebody else", &Person{Username: "another"}, ApprovalRequest{}, ErrApprovalNotRequested},
		{"of somebody unknown", nil, ApprovalRequest{}, ErrApprovalNotRequested},
		{"requested", &Person{Username: "another"}, requested, nil},
	} {
		store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: tt.creator, ApprovalRequest: tt.request, Draft: Draft{Texts: validTexts}}}
		_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: true})
		if !errors.Is(err, tt.want) || (store.changes == 1) != (tt.want == nil) {
			t.Errorf("%s: got error %v and %d changes, want %v", tt.name, err, store.changes, tt.want)
		}
	}
}

func TestOnlyReadyCampaignsWaitForApproval(t *testing.T) {
	invalid := []Text{{Language: "tr", Variant: content.A}}
	outdated := []Text{{Language: "tr", Variant: content.A, Content: validContent, WrittenFor: &unknownCity}}
	gap := []segment.Gap{{Quote: "kadın", Reason: segment.NotSelectable}}
	var declined *compose.DeclinedError
	var old *OutdatedTextsError
	for name, tt := range map[string]struct {
		saved Campaign
		check func(error) bool
	}{
		"ready":         {Campaign{Version: 1, Draft: Draft{Texts: validTexts}}, func(err error) bool { return err == nil }},
		"another one":   {Campaign{Version: 2, Draft: Draft{Texts: validTexts}}, func(err error) bool { return errors.Is(err, ErrVersionConflict) }},
		"approved":      {Campaign{Version: 1, ApprovedAt: new(time.Now())}, func(err error) bool { return errors.Is(err, ErrAlreadyApproved) }},
		"declined":      {Campaign{Version: 1, Declined: "fraud", Draft: Draft{Texts: validTexts}}, func(err error) bool { return errors.As(err, &declined) }},
		"unclear":       {Campaign{Version: 1, Origin: Origin{Unsupported: gap}, Draft: Draft{Texts: validTexts}}, func(err error) bool { return errors.Is(err, ErrUnclearSegment) }},
		"invalid text":  {Campaign{Version: 1, Draft: Draft{Texts: invalid}}, func(err error) bool { return errors.Is(err, ErrInvalidContent) }},
		"outdated text": {Campaign{Version: 1, Draft: Draft{Texts: outdated}}, func(err error) bool { return errors.As(err, &old) }},
	} {
		store := &fakeStore{saved: tt.saved}
		_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).RequestApproval(t.Context(), "id", "someone", 1)
		if !tt.check(err) || (store.changes == 1) != (err == nil) {
			t.Errorf("%s: got error %v and %d changes", name, err, store.changes)
		}
	}
}

func TestSavingTheSameDraftChangesNothing(t *testing.T) {
	ankara := segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}}
	english := Text{Language: "en", Variant: content.A, Content: validContent}
	longer := validTexts[0]
	longer.SMS += "!"
	for _, tt := range []struct {
		name    string
		draft   Draft
		changes int
	}{
		{"the same", Draft{Texts: []Text{validTexts[0], english}}, 0},
		{"another order", Draft{Texts: []Text{english, validTexts[0]}}, 0},
		{"another text", Draft{Texts: []Text{longer, english}}, 1},
		{"one text less", Draft{Texts: validTexts}, 1},
		{"another rule", Draft{Rule: ankara, Texts: []Text{validTexts[0], english}}, 1},
		{"a test", Draft{AngleB: content.Benefit, Texts: []Text{validTexts[0], english}}, 1},
	} {
		store := &fakeStore{saved: Campaign{Version: 1, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: []Text{validTexts[0], english}}}}
		if _, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Update(t.Context(), "id", "", 1, KnownRequest{}, tt.draft); err != nil {
			t.Errorf("%s: %v", tt.name, err)
		}
		if store.changes != tt.changes {
			t.Errorf("%s: got %d changes, want %d", tt.name, store.changes, tt.changes)
		}
	}
}
