package campaign

import (
	"errors"
	"slices"
	"testing"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

func TestAMissingTextMustBeAccepted(t *testing.T) {
	text := func(language string) Text {
		return Text{Language: language, Variant: content.A, Content: validContent}
	}

	tests := []struct {
		name     string
		spoken   []string
		texts    []Text
		accepted []string
		want     []string
	}{
		{"every text is there", []string{"tr", "en"}, []Text{text("tr"), text("en")}, nil, nil},
		{"nobody speaks English", []string{"tr"}, []Text{text("tr")}, nil, nil},
		{"the English text failed", []string{"tr", "en"}, []Text{text("tr")}, nil, []string{"en"}},
		{"that was accepted", []string{"tr", "en"}, []Text{text("tr")}, []string{"en"}, nil},
		{"another language was accepted", []string{"en"}, []Text{text("tr")}, []string{"de"}, []string{"en"}},
		{"no text is planned for German", []string{"de"}, []Text{text("tr")}, nil, nil},
		{"the language is unknown", []string{""}, []Text{text("tr")}, nil, nil},
		{"nobody needs the main text", []string{"en"}, []Text{text("en")}, nil, nil},
		{"the main text cannot be replaced", []string{"en", "de"}, []Text{text("en")}, []string{"tr"}, []string{"tr"}},
		{"nothing is left to fall back to", []string{"en"}, nil, []string{"en"}, []string{"tr"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: bySomeone, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: tt.texts}}}
			_, err := NewService(store, fakeAudience{languages: tt.spoken}, nil, content.Languages{"tr", "en"}).
				Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: true, FallbacksAccepted: tt.accepted})

			var got []string
			if missing, ok := errors.AsType[*MissingTextsError](err); ok {
				got = missing.Languages
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(got, tt.want) || (store.changes == 1) != (tt.want == nil) {
				t.Errorf("got %q missing and %d changes, want %q", got, store.changes, tt.want)
			}
		})
	}
}

func TestTextBMustExistWhereItIsNeeded(t *testing.T) {
	text := func(language string, variant content.Variant) Text {
		return Text{Language: language, Variant: variant, Content: validContent}
	}
	tr, en, trB, enB := text("tr", content.A), text("en", content.A), text("tr", content.B), text("en", content.B)
	both := []string{"tr", "en"}

	tests := []struct {
		name     string
		spoken   []string
		angle    content.Angle
		texts    []Text
		accepted []string
		want     []string
	}{
		{"no test", both, "", []Text{tr, en}, nil, nil},
		{"all texts are there", both, content.Urgency, []Text{tr, trB, en, enB}, nil, nil},
		{"the English text B failed", both, content.Urgency, []Text{tr, trB, en}, nil, []string{"en"}},
		{"accepting a fallback does not help", both, content.Urgency, []Text{tr, trB, en}, []string{"en"}, []string{"en"}},
		{"every text B failed", both, content.Urgency, []Text{tr, en}, nil, []string{"tr", "en"}},
		{"English gets both main texts", both, content.Urgency, []Text{tr, trB}, []string{"en"}, nil},
		{"nobody speaks English anymore", []string{"tr"}, content.Urgency, []Text{tr, trB, en}, nil, nil},
		// The fake audience always has a Turk who may not be contacted.
		{"no Turk may be contacted", []string{"en"}, content.Urgency, []Text{tr, en, enB}, nil, nil},
		{"German falls back to the main text", []string{"en", "de"}, content.Urgency, []Text{tr, en, enB}, nil, []string{"tr"}},
		{"an unknown language falls back too", []string{"en", ""}, content.Urgency, []Text{tr, en, enB}, nil, []string{"tr"}},
		{"an accepted fallback needs the main text B", []string{"en"}, content.Urgency, []Text{tr}, []string{"en"}, []string{"tr"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: bySomeone, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: tt.texts, AngleB: tt.angle}}}
			_, err := NewService(store, fakeAudience{languages: tt.spoken}, nil, content.Languages{"tr", "en"}).
				Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: true, FallbacksAccepted: tt.accepted})

			var got []string
			if missing, ok := errors.AsType[*MissingVariantError](err); ok {
				got = missing.Languages
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(got, tt.want) || (store.changes == 1) != (tt.want == nil) {
				t.Errorf("got %q missing and %d changes, want %q", got, store.changes, tt.want)
			}
		})
	}
}

func TestARequestNeedsTextBWhereItIsNeeded(t *testing.T) {
	english := validTexts[0]
	english.Language = "en"
	turkishB := validTexts[0]
	turkishB.Variant = content.B
	for name, tt := range map[string]struct {
		spoken []string
		want   []string
	}{
		"somebody speaks English": {[]string{"tr", "en"}, []string{"en"}},
		"nobody does":             {[]string{"tr", "de"}, nil},
	} {
		store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: bySomeone, Origin: Origin{Language: "tr"}, Draft: Draft{
			Texts: []Text{validTexts[0], turkishB, english}, AngleB: content.Urgency,
		}}}
		_, err := NewService(store, fakeAudience{languages: tt.spoken}, nil, content.Languages{"tr", "en"}).RequestApproval(t.Context(), "id", "someone", 1)
		missing, _ := errors.AsType[*MissingVariantError](err)
		if (missing == nil) != (tt.want == nil) || missing != nil && !slices.Equal(missing.Languages, tt.want) || missing == nil && err != nil {
			t.Errorf("%s: got error %v, want %q missing", name, err, tt.want)
		}
	}
}

func TestInvalidVariantsAreNotSaved(t *testing.T) {
	a, b := validTexts[0], validTexts[0]
	b.Variant = content.B
	unnamed := validTexts[0]
	unnamed.Variant = "c"

	for name, tt := range map[string]struct {
		draft Draft
		valid bool
	}{
		"a test":              {Draft{Texts: []Text{a, b}, AngleB: content.Reminder}, true},
		"B without an angle":  {Draft{Texts: []Text{a, b}}, false},
		"an unknown angle":    {Draft{Texts: []Text{a}, AngleB: "fear"}, false},
		"text B twice":        {Draft{Texts: []Text{a, b, b}, AngleB: content.Reminder}, false},
		"an unknown variant":  {Draft{Texts: []Text{a, unnamed}, AngleB: content.Reminder}, false},
		"text B is not there": {Draft{Texts: []Text{a}, AngleB: content.Reminder}, true},
	} {
		store := &fakeStore{saved: Campaign{Version: 1, Origin: Origin{Language: "tr"}}}
		_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Update(t.Context(), "id", "", 1, KnownRequest{}, tt.draft)
		if tt.valid != (err == nil) || !tt.valid && !errors.Is(err, ErrInvalidContent) {
			t.Errorf("%s: got error %v", name, err)
		}
	}
}

func TestATextForAnotherAudienceMustBeChecked(t *testing.T) {
	inAnkara := segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}}
	everyone := segment.Rule{}
	text := func(writtenFor *segment.Rule) []Text {
		return []Text{{Language: "tr", Variant: content.A, Content: validContent, WrittenFor: writtenFor}}
	}
	recheck := text(nil)
	recheck[0].Recheck = true

	tests := []struct {
		name  string
		saved *segment.Rule
		// edits are saved one after the other.
		edits []Draft
		want  []string
	}{
		{"nothing changes", nil, []Draft{{Rule: everyone, Texts: text(nil)}}, nil},
		{"the rule changes", nil, []Draft{{Rule: inAnkara, Texts: text(&everyone)}}, []string{"tr.a"}},
		{"the browser does not say so", nil, []Draft{{Rule: inAnkara, Texts: text(nil)}}, []string{"tr.a"}},
		{"it does not say so later either", nil, []Draft{{Rule: inAnkara, Texts: text(nil)}, {Rule: inAnkara, Texts: text(nil)}}, []string{"tr.a"}},
		{"the rule changes back", nil, []Draft{{Rule: inAnkara, Texts: text(&everyone)}, {Rule: everyone, Texts: text(&everyone)}}, nil},
		{"the text is checked or written again", &everyone, []Draft{{Rule: inAnkara, Texts: text(&inAnkara)}}, nil},
		{"text A was written again", nil, []Draft{{Rule: everyone, Texts: recheck}}, []string{"tr.a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: bySomeone, Origin: Origin{Language: "tr"}, Draft: Draft{Rule: everyone, Texts: text(tt.saved)}}}
			service := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"})
			for _, edit := range tt.edits {
				if _, err := service.Update(t.Context(), "id", "", 1, KnownRequest{}, edit); err != nil {
					t.Fatalf("update: %v", err)
				}
			}
			_, err := service.Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: true})

			var got []string
			if outdated, ok := errors.AsType[*OutdatedTextsError](err); ok {
				got = outdated.Texts
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got outdated texts %q, want %q", got, tt.want)
			}
		})
	}
}
