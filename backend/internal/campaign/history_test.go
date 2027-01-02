package campaign

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

func inCity(city string) segment.Rule {
	return segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{city}}}}
}

func TestRestoringChecksTheOldDraftAgain(t *testing.T) {
	old := Snapshot{Draft: Draft{Rule: inCity("Ankara"), Texts: validTexts}, Unsupported: []segment.Gap{{Quote: "x", Reason: segment.NotSelectable, Effect: segment.Wider}}}
	now := Campaign{Version: 7, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: validTexts}}
	seen := time.Now()
	approved := now
	approved.ApprovedAt = new(time.Now())
	isInvalid := func(err error) bool { return errors.As(err, new(*validation.Error)) }
	is := func(want error) func(error) bool { return func(err error) bool { return errors.Is(err, want) } }

	for name, tt := range map[string]struct {
		saved         Campaign
		old           Snapshot
		version, from int
		check         func(error) bool
		changes       int
	}{
		"an old version":       {now, old, 7, 3, is(nil), 1},
		"the draft of now":     {now, now.Snapshot(), 7, 3, is(nil), 0},
		"somebody was faster":  {now, old, 6, 3, is(ErrVersionConflict), 0},
		"approved":             {approved, old, 7, 3, is(ErrAlreadyApproved), 0},
		"no such version":      {now, old, 7, 4, is(ErrRevisionNotFound), 0},
		"a city that is gone":  {now, Snapshot{Draft: Draft{Rule: inCity("Atlantis"), Texts: validTexts}}, 7, 3, isInvalid, 0},
		"a language not known": {now, Snapshot{Draft: Draft{Texts: []Text{{Language: "xx", Variant: content.A}}}}, 7, 3, is(ErrInvalidContent), 0},
	} {
		tt.saved.FillLanguages("tr")
		tt.old.FillLanguages("tr")
		store := &fakeStore{saved: tt.saved, revisions: map[int]Snapshot{3: tt.old}}
		_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Restore(t.Context(), "id", "ada", Restoration{Version: tt.version, From: tt.from, Request: KnownRequest{At: &seen}})
		if !tt.check(err) || store.changes != tt.changes {
			t.Errorf("%s: got error %v and %d changes", name, err, store.changes)
		}
		if want := (Edit{Before: tt.saved, After: tt.old, RestoredFrom: 3, KnownRequest: KnownRequest{At: &seen}}); tt.changes == 1 && !reflect.DeepEqual(store.lastEdit, want) {
			t.Errorf("%s: got %+v, want %+v", name, store.lastEdit, want)
		}
	}
}

func TestAnEditNamesTheRequestThatItMayEnd(t *testing.T) {
	seen := KnownRequest{At: new(time.Now())}
	store := &fakeStore{saved: Campaign{Version: 1, Origin: Origin{Language: "tr"}}}
	if _, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Update(t.Context(), "id", "ada", 1, seen, Draft{Texts: validTexts}); err != nil || store.lastEdit.KnownRequest != seen {
		t.Errorf("got %+v, error %v", store.lastEdit.KnownRequest, err)
	}
}

// A text that was written for another rule stays outdated after a return.
func TestARestoredTextIsStillOutdated(t *testing.T) {
	texts := []Text{validTexts[0]}
	texts[0].WrittenFor = new(segment.Rule{})
	store := &fakeStore{
		saved:     Campaign{Version: 2, CreatedBy: bySomeone, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: validTexts}},
		revisions: map[int]Snapshot{1: {Draft: Draft{Rule: inCity("Ankara"), Texts: texts}}},
	}
	service := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"})
	if _, err := service.Restore(t.Context(), "id", "ada", Restoration{Version: 2, From: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RequestApproval(t.Context(), "id", "ada", 2); !errors.As(err, new(*OutdatedTextsError)) {
		t.Errorf("got error %v", err)
	}
}

func TestCompare(t *testing.T) {
	a := validTexts[0]
	english, edited, checked, outdated := a, a, a, a
	english.Language = "en"
	edited.SMS += "!"
	checked.Edited = true
	outdated.WrittenFor = new(segment.Rule{})
	change := func(language, change string) TextChange { return TextChange{language, content.A, change} }

	for name, tt := range map[string]struct {
		before, after Draft
		want          Changes
	}{
		"nothing":             {Draft{Texts: []Text{a, english}}, Draft{Texts: []Text{english, a}}, Changes{}},
		"a text":              {Draft{Texts: []Text{a}}, Draft{Texts: []Text{edited}}, Changes{Texts: []TextChange{change("tr", "edited")}}},
		"a judgement":         {Draft{Texts: []Text{a}}, Draft{Texts: []Text{checked}}, Changes{Texts: []TextChange{change("tr", "checked")}}},
		"added and removed":   {Draft{Texts: []Text{a}}, Draft{Texts: []Text{english}}, Changes{Texts: []TextChange{change("en", "added"), change("tr", "removed")}}},
		"only the rule":       {Draft{Texts: []Text{a}}, Draft{Rule: inCity("Ankara"), Texts: []Text{outdated}}, Changes{Rule: true}},
		"the angle of a test": {Draft{}, Draft{AngleB: content.Reminder}, Changes{AngleB: true}},
	} {
		if tt.want.Texts == nil {
			tt.want.Texts = []TextChange{}
		}
		if got := Compare(Snapshot{Draft: tt.before}, Snapshot{Draft: tt.after}); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, tt.want)
		}
	}
}
