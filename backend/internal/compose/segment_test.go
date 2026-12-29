package compose

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"smart-campaign-composer/internal/segment"
)

const (
	validAnswer     = `{"language":"tr","rule":{"conditions":[{"type":"city","cities":["istanbul"]}]},"unsupported":[{"quote":"hava durumu","reason":"not_selectable","replaced_by":null}]}`
	unknownCity     = `{"language":"tr","rule":{"conditions":[{"type":"city","cities":["Atlantis"]}]},"unsupported":[]}`
	unknownReason   = `{"language":"tr","rule":{"conditions":[]},"unsupported":[{"quote":"x","reason":"because","replaced_by":null}]}`
	missingRule     = `{"language":"tr","unsupported":[]}`
	missingList     = `{"language":"tr","rule":{"conditions":[]}}`
	missingLanguage = `{"rule":{"conditions":[]},"unsupported":[]}`
	injectedField   = `{"language":"tr","rule":{"conditions":[]},"unsupported":[],"sql":"DROP TABLE customers"}`
)

// scriptedModel returns its answers in order and records the requests.
type scriptedModel struct {
	answers  []string
	err      error
	requests []SegmentRequest
}

func (m *scriptedModel) ProposeSegment(_ context.Context, request SegmentRequest) ([]byte, error) {
	m.requests = append(m.requests, request)
	if m.err != nil {
		return nil, m.err
	}
	return []byte(m.answers[len(m.requests)-1]), nil
}

type fixedVocabulary struct{}

func (fixedVocabulary) Vocabulary(context.Context) (segment.Vocabulary, error) {
	return segment.Vocabulary{Cities: []string{"İstanbul", "Ankara"}}, nil
}

func TestComposeReturnsAVerifiedRule(t *testing.T) {
	model := &scriptedModel{answers: []string{validAnswer}}

	got, err := NewSegmentComposer(model, fixedVocabulary{}).Compose(t.Context(), "  İstanbul  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := SegmentProposal{
		Language:    "tr",
		Rule:        segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"İstanbul"}}}},
		Unsupported: []segment.Gap{{Quote: "hava durumu", Reason: segment.NotSelectable, Effect: segment.Wider}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if model.requests[0].Brief != "İstanbul" {
		t.Errorf("brief was not trimmed: %q", model.requests[0].Brief)
	}
}

func TestComposeAsksForACorrection(t *testing.T) {
	model := &scriptedModel{answers: []string{unknownCity, validAnswer}}

	if _, err := NewSegmentComposer(model, fixedVocabulary{}).Compose(t.Context(), "Atlantis"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	correction := model.requests[1].Correction
	if correction == nil {
		t.Fatal("second request has no correction")
	}
	if correction.RejectedAnswer != unknownCity || !strings.Contains(correction.Problem, "Atlantis") {
		t.Errorf("correction does not explain the problem: %+v", correction)
	}
}

func TestComposeGivesUpAfterASecondBadAnswer(t *testing.T) {
	for _, badAnswer := range []string{unknownCity, unknownReason, missingRule, missingList, missingLanguage, injectedField, "not json"} {
		model := &scriptedModel{answers: []string{badAnswer, badAnswer}}

		_, err := NewSegmentComposer(model, fixedVocabulary{}).Compose(t.Context(), "brief")
		if !errors.Is(err, ErrUnusableAnswer) {
			t.Errorf("answer %s: got error %v, want %v", badAnswer, err, ErrUnusableAnswer)
		}
		if len(model.requests) != maxAttempts {
			t.Errorf("answer %s: got %d requests, want %d", badAnswer, len(model.requests), maxAttempts)
		}
	}
}

func TestComposeDoesNotRetryARefusal(t *testing.T) {
	model := &scriptedModel{err: ErrRefused}

	_, err := NewSegmentComposer(model, fixedVocabulary{}).Compose(t.Context(), "brief")
	if !errors.Is(err, ErrRefused) {
		t.Errorf("got error %v, want %v", err, ErrRefused)
	}
	if len(model.requests) != 1 {
		t.Errorf("got %d requests, want 1", len(model.requests))
	}
}

func TestComposeRejectsInvalidBriefs(t *testing.T) {
	for name, brief := range map[string]string{
		"blank":    " \n ",
		"too long": strings.Repeat("ş", maxBriefLength+1),
	} {
		t.Run(name, func(t *testing.T) {
			model := &scriptedModel{}
			_, err := NewSegmentComposer(model, fixedVocabulary{}).Compose(t.Context(), brief)
			if !errors.Is(err, ErrInvalidBrief) {
				t.Errorf("got error %v, want %v", err, ErrInvalidBrief)
			}
			if len(model.requests) != 0 {
				t.Error("the model was called for an invalid brief")
			}
		})
	}
}
