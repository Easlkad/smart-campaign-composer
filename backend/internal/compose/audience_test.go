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

func (s *countingStore) CountOverlaps(_ context.Context, groups []segment.Group) ([]segment.Overlap, error) {
	s.counted++
	meets := make([]bool, len(groups))
	meets[0] = true
	return []segment.Overlap{{Meets: meets, Customers: 7}}, nil
}

func TestReadingsAreCountedOnlyForAValidOr(t *testing.T) {
	city := func(name string) segment.Condition { return segment.City{Cities: []string{name}} }
	member := segment.Group{Conditions: []segment.Condition{segment.Membership{Days: segment.AtLeast(1)}}}
	tests := []struct {
		name     string
		rule     segment.Rule
		readings int
		counted  int
		invalid  bool
	}{
		{"no or", segment.Rule{Conditions: []segment.Condition{city("Ankara")}}, 0, 0, false},
		{"or", segment.Rule{Conditions: []segment.Condition{city("Ankara")}, AnyOf: []segment.Group{member, member}}, 2, 1, false},
		{"unknown city", segment.Rule{Conditions: []segment.Condition{city("Atlantis")}, AnyOf: []segment.Group{member, member}}, 0, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &countingStore{}
			got, err := NewAudienceCounter(store).Readings(t.Context(), tt.rule)
			if len(got) != tt.readings || store.counted != tt.counted || (err != nil) != tt.invalid {
				t.Errorf("got %+v after %d queries, error %v", got, store.counted, err)
			}
		})
	}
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
