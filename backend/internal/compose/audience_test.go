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
	return segment.Audience{Total: 7}, nil
}

func TestCountRejectsAnInvalidRuleBeforeQuerying(t *testing.T) {
	store := &countingStore{}
	rule := segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Atlantis"}}}}

	_, err := NewAudienceCounter(store).Count(t.Context(), rule)

	var validationError *validation.Error
	if !errors.As(err, &validationError) {
		t.Errorf("got error %v, want a validation.Error", err)
	}
	if store.counted != 0 {
		t.Error("an invalid rule reached the store")
	}
}

func TestCountReturnsTheAudienceOfAValidRule(t *testing.T) {
	got, err := NewAudienceCounter(&countingStore{}).Count(t.Context(), segment.Rule{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Total != 7 {
		t.Errorf("got total %d, want 7", got.Total)
	}
}
