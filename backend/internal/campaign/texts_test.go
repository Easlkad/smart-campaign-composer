package campaign

import (
	"errors"
	"slices"
	"testing"

	"smart-campaign-composer/internal/content"
)

func TestAMissingTextMustBeAccepted(t *testing.T) {
	text := func(language string) content.Text { return content.Text{Language: language, Content: validContent} }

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
