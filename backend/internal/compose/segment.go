// Package compose turns a marketer's brief into campaign parts with the help
// of an LLM, and lets nothing through that the backend has not verified.
package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

const maxAttempts = 2

var (
	ErrRefused          = errors.New("the model declined to process the brief")
	ErrUnusableAnswer   = errors.New("the model did not return a valid answer")
	ErrModelUnavailable = errors.New("the model could not be reached")
	ErrModelLimit       = errors.New("the hourly limit of calls to the model is reached")
)

// SegmentRequest is everything the model may know. It never contains
// customer data.
type SegmentRequest struct {
	Brief      string
	Vocabulary segment.Vocabulary
	// Correction is set when a previous answer was rejected.
	Correction *Correction
}

// Correction tells the model what was wrong with its previous answer.
type Correction struct {
	RejectedAnswer string
	Problem        string
}

// SegmentModel returns its answer as unverified JSON, in the shape of
// SegmentProposal.
type SegmentModel interface {
	ProposeSegment(ctx context.Context, request SegmentRequest) ([]byte, error)
}

// VocabularySource provides the values that a rule may refer to.
type VocabularySource interface {
	Vocabulary(ctx context.Context) (segment.Vocabulary, error)
}

// SegmentProposal is a verified answer.
type SegmentProposal struct {
	// Language is the one of the brief, and so the main one of the campaign.
	Language string       `json:"language"`
	Rule     segment.Rule `json:"rule"`
	// Unsupported lists the parts of the brief that the rule cannot express,
	// so that the marketer sees them instead of getting a wrong audience.
	Unsupported []segment.Gap `json:"unsupported"`
}

// SegmentComposer writes segment rules from briefs.
type SegmentComposer struct {
	model      SegmentModel
	vocabulary VocabularySource
}

func NewSegmentComposer(model SegmentModel, vocabulary VocabularySource) *SegmentComposer {
	return &SegmentComposer{model: model, vocabulary: vocabulary}
}

// Compose gives the model one chance to correct an answer that fails
// verification.
func (c *SegmentComposer) Compose(ctx context.Context, brief string) (SegmentProposal, error) {
	brief, err := CleanBrief(brief)
	if err != nil {
		return SegmentProposal{}, err
	}
	vocabulary, err := c.vocabulary.Vocabulary(ctx)
	if err != nil {
		return SegmentProposal{}, err
	}

	request := SegmentRequest{Brief: brief, Vocabulary: vocabulary}
	var problem error
	for range maxAttempts {
		answer, err := c.model.ProposeSegment(ctx, request)
		if err != nil {
			return SegmentProposal{}, fmt.Errorf("propose segment: %w", err)
		}

		var proposal SegmentProposal
		proposal, problem = verifySegment(answer, brief, vocabulary)
		if problem == nil {
			return proposal, nil
		}
		request.Correction = &Correction{RejectedAnswer: string(answer), Problem: problem.Error()}
	}
	return SegmentProposal{}, fmt.Errorf("%w: %w", ErrUnusableAnswer, problem)
}

func verifySegment(answer []byte, brief string, vocabulary segment.Vocabulary) (SegmentProposal, error) {
	decoder := json.NewDecoder(bytes.NewReader(answer))
	decoder.DisallowUnknownFields()

	var decoded struct {
		Language    string        `json:"language"`
		Rule        *segment.Rule `json:"rule"`
		Unsupported []segment.Gap `json:"unsupported"`
	}
	if err := decoder.Decode(&decoded); err != nil {
		return SegmentProposal{}, fmt.Errorf("decode answer: %w", err)
	}
	if !content.IsLanguage(decoded.Language) {
		return SegmentProposal{}, fmt.Errorf("language: %w", ErrInvalidLanguage)
	}
	if decoded.Rule == nil {
		return SegmentProposal{}, errors.New("rule is required")
	}
	if decoded.Unsupported == nil {
		return SegmentProposal{}, errors.New("unsupported is required, use an empty list when everything is covered")
	}

	rule := decoded.Rule.WithKnownSpelling(vocabulary)
	if err := rule.Validate(vocabulary); err != nil {
		return SegmentProposal{}, err
	}
	gaps, err := segment.ResolveGaps(decoded.Unsupported, rule, brief)
	if err != nil {
		return SegmentProposal{}, err
	}
	return SegmentProposal{Language: decoded.Language, Rule: rule, Unsupported: gaps}, nil
}
