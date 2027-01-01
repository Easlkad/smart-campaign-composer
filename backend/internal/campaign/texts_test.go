package campaign

import (
	"errors"
	"slices"
	"testing"

	"smart-campaign-composer/internal/content"
)

func TestAMissingTextMustBeAccepted(t *testing.T) {
	text := func(language string) content.Text {
		return content.Text{Language: language, Variant: content.A, Content: validContent}
	}

	tests := []struct {
		name     string
		spoken   []string
		texts    []content.Text
		accepted []string
		want     []string
	}{
		{"every text is there", []string{"tr", "en"}, []content.Text{text("tr"), text("en")}, nil, nil},
		{"nobody speaks English", []string{"tr"}, []content.Text{text("tr")}, nil, nil},
		{"the English text failed", []string{"tr", "en"}, []content.Text{text("tr")}, nil, []string{"en"}},
		{"that was accepted", []string{"tr", "en"}, []content.Text{text("tr")}, []string{"en"}, nil},
		{"another language was accepted", []string{"en"}, []content.Text{text("tr")}, []string{"de"}, []string{"en"}},
		{"no text is planned for German", []string{"de"}, []content.Text{text("tr")}, nil, nil},
		{"the language is unknown", []string{""}, []content.Text{text("tr")}, nil, nil},
		{"nobody needs the main text", []string{"en"}, []content.Text{text("en")}, nil, nil},
		{"the main text cannot be replaced", []string{"en", "de"}, []content.Text{text("en")}, []string{"tr"}, []string{"tr"}},
		{"nothing is left to fall back to", []string{"en"}, nil, []string{"en"}, []string{"tr"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{saved: Campaign{Version: 1, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: tt.texts}}}
			_, err := NewService(store, fakeAudience{languages: tt.spoken}).
				Approve(t.Context(), "id", Approval{Version: 1, FallbacksAccepted: tt.accepted})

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

func TestTextBMustExistInEveryLanguage(t *testing.T) {
	text := func(language string, variant content.Variant) content.Text {
		return content.Text{Language: language, Variant: variant, Content: validContent}
	}
	tr, en, trB, enB := text("tr", content.A), text("en", content.A), text("tr", content.B), text("en", content.B)

	tests := []struct {
		name     string
		angle    content.Angle
		texts    []content.Text
		accepted []string
		want     []string
	}{
		{"no test", "", []content.Text{tr, en}, nil, nil},
		{"all texts are there", content.Urgency, []content.Text{tr, trB, en, enB}, nil, nil},
		{"the English text B failed", content.Urgency, []content.Text{tr, trB, en}, nil, []string{"en"}},
		{"accepting a fallback does not help", content.Urgency, []content.Text{tr, trB, en}, []string{"en"}, []string{"en"}},
		{"every text B failed", content.Urgency, []content.Text{tr, en}, nil, []string{"tr", "en"}},
		{"English gets both main texts", content.Urgency, []content.Text{tr, trB}, []string{"en"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{saved: Campaign{Version: 1, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: tt.texts, AngleB: tt.angle}}}
			_, err := NewService(store, fakeAudience{languages: []string{"tr", "en"}}).
				Approve(t.Context(), "id", Approval{Version: 1, FallbacksAccepted: tt.accepted})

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

func TestInvalidVariantsAreNotSaved(t *testing.T) {
	a, b := validTexts[0], validTexts[0]
	b.Variant = content.B
	unnamed := validTexts[0]
	unnamed.Variant = "c"

	for name, tt := range map[string]struct {
		draft Draft
		valid bool
	}{
		"a test":              {Draft{Texts: []content.Text{a, b}, AngleB: content.Reminder}, true},
		"B without an angle":  {Draft{Texts: []content.Text{a, b}}, false},
		"an unknown angle":    {Draft{Texts: []content.Text{a}, AngleB: "fear"}, false},
		"text B twice":        {Draft{Texts: []content.Text{a, b, b}, AngleB: content.Reminder}, false},
		"an unknown variant":  {Draft{Texts: []content.Text{a, unnamed}, AngleB: content.Reminder}, false},
		"text B is not there": {Draft{Texts: []content.Text{a}, AngleB: content.Reminder}, true},
	} {
		store := &fakeStore{saved: Campaign{Origin: Origin{Language: "tr"}}}
		_, err := NewService(store, fakeAudience{}).Update(t.Context(), "id", 1, tt.draft)
		if tt.valid != (err == nil) || !tt.valid && !errors.Is(err, ErrInvalidContent) {
			t.Errorf("%s: got error %v", name, err)
		}
	}
}
