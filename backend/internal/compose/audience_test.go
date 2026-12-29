package compose

import (
	"context"
	"errors"
	"testing"

	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

type countingStore struct {
	fixedVocabulary
	counted int
}

func (s *countingStore) CountAudience(context.Context, segment.Rule) (segment.Audience, error) {
	s.counted++
	return segment.Audience{Total: 7, Languages: []segment.LanguageAudience{
		{Language: "tr"}, {Language: "en"}, {Language: "de"}, {Language: ""},
	}}, nil
}

func TestCountRejectsAnInvalidRuleBeforeQuerying(t *testing.T) {
	store := &countingStore{}
	rule := segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Atlantis"}}}}

	_, err := NewAudienceCounter(store).Count(t.Context(), rule, "tr")

	var validationError *validation.Error
	if !errors.As(err, &validationError) {
		t.Errorf("got error %v, want a validation.Error", err)
	}
	if store.counted != 0 {
		t.Error("an invalid rule reached the store")
	}
}

func TestCountSaysWhichTextEverybodyGets(t *testing.T) {
	// The customers speak Turkish, English, German and an unknown language.
	for mainLanguage, want := range map[string][]string{
		"tr": {"tr", "en", "tr", "tr"},
		"en": {"tr", "en", "en", "en"},
		"de": {"tr", "en", "de", "de"},
	} {
		got, err := NewAudienceCounter(&countingStore{}).Count(t.Context(), segment.Rule{}, mainLanguage)
		if err != nil || got.Total != 7 {
			t.Fatalf("got %+v, error %v", got, err)
		}
		for i, group := range got.Languages {
			if group.TextLanguage != want[i] {
				t.Errorf("a brief in %q: customers who speak %q get %q, want %q", mainLanguage, group.Language, group.TextLanguage, want[i])
			}
		}
	}
	if _, err := NewAudienceCounter(&countingStore{}).Count(t.Context(), segment.Rule{}, "Turkish"); !errors.Is(err, ErrInvalidLanguage) {
		t.Errorf("got error %v, want %v", err, ErrInvalidLanguage)
	}
}
