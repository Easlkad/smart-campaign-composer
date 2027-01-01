package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/seed"
	"smart-campaign-composer/internal/segment"
)

const (
	ankara  = `{"type":"city","cities":["Ankara"]}`
	izmir   = `{"type":"city","cities":["İzmir"]}`
	both    = `{"type":"city","cities":["İzmir","Ankara"]}`
	bought  = `{"type":"orders","count":{"min":1},"within_days":30}`
	nothing = `{"type":"orders","count":{"max":0},"within_days":30}`
	once    = `{"type":"orders","count":{"min":1,"max":1},"within_days":30}`
	rarely  = `{"type":"orders","count":{"max":1},"within_days":30}`
	longer  = `{"type":"orders","count":{"min":1},"within_days":90}`
)

func TestRulesAreComparedByMeaning(t *testing.T) {
	tests := []struct {
		a, b string
		same bool
	}{
		{`{"any":[` + ankara + `,` + izmir + `]}`, both, true},
		{`{"any":[` + nothing + `,` + once + `]}`, rarely, true},
		{`{"all":[` + ankara + `,{"any":[` + bought + `,` + longer + `]}]}`,
			`{"any":[{"all":[` + ankara + `,` + bought + `]},{"all":[` + longer + `,` + ankara + `]}]}`, true},
		{`{"all":[` + ankara + `,` + bought + `]}`, `{"any":[` + ankara + `,` + bought + `]}`, false},
		{bought, longer, false},
		{bought, nothing, false},
		{`{"all":[]}`, ankara, false},
		{`{"all":[` + ankara + `,` + izmir + `]}`, `{"any":[]}`, true},
	}
	for _, tt := range tests {
		if got := equivalent(parse(t, tt.a), parse(t, tt.b)); got != tt.same {
			t.Errorf("equivalent(%s, %s) = %v", tt.a, tt.b, got)
		}
	}
}

func TestEveryShapeIsRead(t *testing.T) {
	want := parse(t, `{"all":[`+ankara+`,{"any":[`+bought+`,{"all":[`+longer+`,`+nothing+`]}]}]}`)
	answers := map[string]string{
		"groups": `{"conditions":[` + ankara + `],"any_of":[{"conditions":[` + bought + `]},{"conditions":[` + longer + `,` + nothing + `]}]}`,
		"tree": `{"nodes":[` + node(1, 0, ankara) + `,{"id":2,"parent":0,"type":"any"},` + node(3, 2, bought) +
			`,{"id":4,"parent":2,"type":"all"},` + node(5, 4, longer) + `,` + node(6, 4, nothing) + `]}`,
	}
	for _, s := range shapes {
		if answers[s.name] == "" {
			continue
		}
		p, err := s.verify([]byte(`{"language":"tr","rule":`+answers[s.name]+`,"unsupported":[]}`), seed.Vocabulary())
		if err != nil || !equivalent(p.rule, want) {
			t.Errorf("%s: got %+v, error %v", s.name, p.rule, err)
		}
	}
}

func TestBrokenTreesAreRejected(t *testing.T) {
	for name, nodes := range map[string]string{
		"loop":             `{"id":1,"parent":2,"type":"any"},{"id":2,"parent":1,"type":"any"}`,
		"unknown parent":   node(1, 7, ankara),
		"same id":          node(1, 0, ankara) + `,` + node(1, 0, bought),
		"empty group":      `{"id":1,"parent":0,"type":"any"}`,
		"condition parent": node(1, 0, ankara) + `,` + node(2, 1, bought),
	} {
		if _, _, err := readTree([]byte(`{"nodes":[` + nodes + `]}`)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestExpectedAnswersAreValid(t *testing.T) {
	cases, err := loadCases([]string{"existing_cases.json", "compound_cases.json", "dev_cases.json", "fresh_cases.json", "second_round_cases.json"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		for _, expected := range c.Accept {
			for _, condition := range expected.rule.conditions() {
				encoded := `{"language":"tr","rule":{"conditions":[` + encode(t, condition) + `]},"unsupported":[]}`
				if _, err := shapes[0].verify([]byte(encoded), seed.Vocabulary()); err != nil {
					t.Errorf("%s: %v", c.id(), err)
				}
			}
		}
	}
}

// savedModel repeats an answer that Claude gave before.
type savedModel string

func (m savedModel) ProposeSegment(context.Context, compose.SegmentRequest) ([]byte, error) {
	return []byte(m), nil
}

type seededVocabulary struct{}

func (seededVocabulary) Vocabulary(context.Context) (segment.Vocabulary, error) {
	return seed.Vocabulary(), nil
}

// The application has adopted the groups. It must understand the answers of
// the measurement in the same way as the measurement did.
func TestTheApplicationReadsTheMeasuredAnswers(t *testing.T) {
	records, err := readRecords("../../../docs/claude-api/64-rule-shapes-second-round-answers.jsonl")
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("the documents are not part of the test image")
	}
	if err != nil || len(records) == 0 {
		t.Fatalf("%d records, error %v", len(records), err)
	}
	groups := shapes[slices.IndexFunc(shapes, func(s shape) bool { return s.name == "groups-2" })]
	for _, r := range records {
		for _, answer := range r.Answers {
			measured, problem := groups.verify([]byte(answer), seed.Vocabulary())
			got, err := compose.NewSegmentComposer(savedModel(answer), seededVocabulary{}).Compose(t.Context(), "brief")
			if (err != nil) != (problem != nil) {
				t.Errorf("%s: got error %v, measured %v", r.Case, err, problem)
				continue
			}
			if err == nil && !equivalent(fromRule(got.Rule), measured.rule) {
				t.Errorf("%s: got %+v from %s", r.Case, got.Rule, answer)
			}
		}
	}
}

func fromRule(rule segment.Rule) expr {
	leaves := func(conditions []segment.Condition) []expr {
		var parts []expr
		for _, condition := range conditions {
			parts = append(parts, leaf(condition))
		}
		return parts
	}
	parts := leaves(rule.Conditions)
	var groups []expr
	for _, group := range rule.AnyOf {
		groups = append(groups, all(leaves(group.Conditions)...))
	}
	if len(groups) > 0 {
		parts = append(parts, anyOf(groups...))
	}
	return all(parts...)
}

func parse(t *testing.T, encoded string) expr {
	t.Helper()
	var e expr
	if err := json.Unmarshal([]byte(encoded), &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func node(id, parent int, condition string) string {
	place, _ := json.Marshal(map[string]int{"id": id, "parent": parent})
	return string(place[:len(place)-1]) + "," + condition[1:]
}

func encode(t *testing.T, condition segment.Condition) string {
	t.Helper()
	rule, err := json.Marshal(segment.Rule{Conditions: []segment.Condition{condition}})
	if err != nil {
		t.Fatal(err)
	}
	return string(rule[len(`{"conditions":[`) : len(rule)-len(`]}`)])
}
