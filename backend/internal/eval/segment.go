// Package eval measures how well a language model understands briefs. It
// asks through the same code as the application, so it also measures the
// verification and the second chance after an invalid answer.
package eval

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/turkish"
)

//go:embed segment_cases.json
var segmentCases []byte

// SegmentCase is a brief together with the answers that a person who knows
// the rules would give. Most briefs have only one.
type SegmentCase struct {
	Group string `json:"group"`
	Name  string `json:"name"`
	Brief string `json:"brief"`
	// Language is the one of the brief. Empty means Turkish.
	Language string            `json:"language"`
	Accept   []ExpectedSegment `json:"accept"`
	// People are the shoppers who belong to the brief. They are missing where
	// the accepted answers mean different people.
	People []string `json:"people"`
}

func LoadSegmentCases() ([]SegmentCase, error) { return loadCases[SegmentCase](segmentCases) }

type ExpectedSegment struct {
	segment.Rule
	Unsupported []ExpectedGap
}

// ExpectedGap must be reported in the words of the brief.
type ExpectedGap struct {
	// Phrase is contained in the quote.
	Phrase string `json:"phrase"`
	// Reason is empty when several are fine.
	Reason segment.GapReason `json:"reason"`
	// ReplacedBy is an index into the expected conditions, see segment.Gap.
	ReplacedBy *int `json:"replaced_by"`
}

func (e *ExpectedSegment) UnmarshalJSON(data []byte) error {
	var raw struct {
		Conditions  json.RawMessage `json:"conditions"`
		AnyOf       json.RawMessage `json:"any_of"`
		Unsupported []ExpectedGap   `json:"unsupported"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	e.Unsupported = raw.Unsupported
	return e.Rule.UnmarshalJSON(fmt.Appendf(nil, `{"conditions":%s,"any_of":%s}`, raw.Conditions, cmp.Or(string(raw.AnyOf), "null")))
}

// Verdict says what an answer would mean for the marketer.
type Verdict string

const (
	Correct Verdict = "correct"
	// NeedlessWarning is a right rule with a complaint about nothing.
	NeedlessWarning Verdict = "needless_warning"
	// Warned is a wrong answer that at least reports a gap.
	Warned Verdict = "wrong_but_warned"
	// WrongLanguage is a right rule with texts in a wrong main language.
	WrongLanguage Verdict = "wrong_language"
	// Silent is the worst: a wrong audience without any warning.
	Silent Verdict = "silently_wrong"
	// NoAnswer means that the marketer gets an error message.
	NoAnswer Verdict = "no_answer"
)

func (c SegmentCase) judge(proposal compose.SegmentProposal, err error) Verdict {
	if err != nil {
		return NoAnswer
	}
	for _, expected := range c.Accept {
		if !expected.Rule.Equal(proposal.Rule) || !expected.gapsAreIn(proposal) {
			continue
		}
		if len(expected.Unsupported) == 0 && len(proposal.Unsupported) > 0 {
			return NeedlessWarning
		}
		if proposal.Language != cmp.Or(c.Language, "tr") {
			return WrongLanguage
		}
		return Correct
	}
	if len(proposal.Unsupported) > 0 {
		return Warned
	}
	return Silent
}

func (e ExpectedSegment) gapsAreIn(proposal compose.SegmentProposal) bool {
	for _, expected := range e.Unsupported {
		isReported := slices.ContainsFunc(proposal.Unsupported, func(gap segment.Gap) bool {
			return turkish.ContainsFold(gap.Quote, expected.Phrase) &&
				(expected.Reason == "" || expected.Reason == gap.Reason) &&
				replacement(e.Rule, expected.ReplacedBy).Equal(replacement(proposal.Rule, gap.ReplacedBy))
		})
		if !isReported {
			return false
		}
	}
	return true
}

// replacement is a rule with only the condition that stands in for a gap, or
// an empty one.
func replacement(rule segment.Rule, index *int) segment.Rule {
	if index == nil {
		return segment.Rule{}
	}
	return segment.Rule{Conditions: rule.Numbered()[*index : *index+1]}
}
