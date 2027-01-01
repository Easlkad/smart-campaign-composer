package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/turkish"
)

// testCase is a brief with every answer that a careful person would accept.
// The expected rule is the full one, also where a shape cannot express it.
type testCase struct {
	Group    string     `json:"group"`
	Name     string     `json:"name"`
	Brief    string     `json:"brief"`
	Language string     `json:"language"`
	Accept   []accepted `json:"accept"`
}

func (c testCase) id() string { return c.Group + "/" + c.Name }

type accepted struct {
	rule expr
	gaps []expectedGap
}

type expectedGap struct {
	Phrase     string            `json:"phrase"`
	Reason     segment.GapReason `json:"reason"`
	ReplacedBy *int              `json:"replaced_by"`
	replacedBy segment.Condition
}

// UnmarshalJSON reads the lists of the usual eval and the rules of this one.
func (a *accepted) UnmarshalJSON(data []byte) error {
	var raw struct {
		Rule        *expr         `json:"rule"`
		Conditions  []expr        `json:"conditions"`
		Unsupported []expectedGap `json:"unsupported"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	a.rule = all(raw.Conditions...)
	if raw.Rule != nil {
		a.rule = *raw.Rule
	}
	for _, expected := range raw.Unsupported {
		if expected.ReplacedBy != nil {
			expected.replacedBy = raw.Conditions[*expected.ReplacedBy].condition
		}
		a.gaps = append(a.gaps, expected)
	}
	return nil
}

// loadCases lets later files replace the cases of earlier ones.
func loadCases(paths []string) ([]testCase, error) {
	var cases []testCase
	for _, path := range paths {
		encoded, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var more []testCase
		if err := json.Unmarshal(encoded, &more); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		cases = slices.DeleteFunc(cases, func(old testCase) bool {
			return slices.ContainsFunc(more, func(c testCase) bool { return c.Name == old.Name })
		})
		cases = append(cases, more...)
	}
	return cases, nil
}

const (
	correct         = "correct"
	needlessWarning = "needless_warning"
	warned          = "incomplete_but_warned"
	wrongLanguage   = "wrong_language"
	silent          = "silently_wrong"
	noAnswer        = "no_answer"
)

func (c testCase) judge(p proposal, err error) string {
	if err != nil {
		return noAnswer
	}
	for _, expected := range c.Accept {
		if !equivalent(expected.rule, p.rule) || !expected.gapsAreIn(p) {
			continue
		}
		if len(expected.gaps) == 0 && len(p.gaps) > 0 {
			return needlessWarning
		}
		if p.language != cmp.Or(c.Language, "tr") {
			return wrongLanguage
		}
		return correct
	}
	if len(p.gaps) > 0 {
		return warned
	}
	return silent
}

func (a accepted) gapsAreIn(p proposal) bool {
	for _, expected := range a.gaps {
		if !slices.ContainsFunc(p.gaps, func(reported gap) bool {
			return turkish.ContainsFold(reported.Quote, expected.Phrase) &&
				(expected.Reason == "" || expected.Reason == reported.Reason) &&
				sameCondition(expected.replacedBy, reported.replacedBy)
		}) {
			return false
		}
	}
	return true
}
