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
}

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
	// ReplacedBy is an index into the expected conditions.
	ReplacedBy *int `json:"replaced_by"`
}

func (e *ExpectedSegment) UnmarshalJSON(data []byte) error {
	var raw struct {
		Conditions  json.RawMessage `json:"conditions"`
		Unsupported []ExpectedGap   `json:"unsupported"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	e.Unsupported = raw.Unsupported
	return e.Rule.UnmarshalJSON(fmt.Appendf(nil, `{"conditions":%s}`, raw.Conditions))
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
		if !sameRule(expected.Rule, proposal.Rule) || !expected.gapsAreIn(proposal) {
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

// sameRule ignores the order of conditions and cities, which has no meaning.
func sameRule(a, b segment.Rule) bool {
	return slices.Equal(canonical(a), canonical(b))
}

func canonical(rule segment.Rule) []string {
	conditions := []string{}
	for _, condition := range rule.Conditions {
		conditions = append(conditions, canonicalCondition(condition))
	}
	slices.Sort(conditions)
	return conditions
}

func canonicalCondition(condition segment.Condition) string {
	if city, ok := condition.(segment.City); ok {
		city.Cities = slices.Sorted(slices.Values(city.Cities))
		condition = city
	}
	encoded, _ := json.Marshal(condition)
	return condition.Type() + string(encoded)
}

func (e ExpectedSegment) gapsAreIn(proposal compose.SegmentProposal) bool {
	for _, expected := range e.Unsupported {
		isReported := slices.ContainsFunc(proposal.Unsupported, func(gap segment.Gap) bool {
			return turkish.ContainsFold(gap.Quote, expected.Phrase) &&
				(expected.Reason == "" || expected.Reason == gap.Reason) &&
				replacement(e.Rule, expected.ReplacedBy) == replacement(proposal.Rule, gap.ReplacedBy)
		})
		if !isReported {
			return false
		}
	}
	return true
}

func replacement(rule segment.Rule, index *int) string {
	if index == nil {
		return ""
	}
	return canonicalCondition(rule.Conditions[*index])
}
