package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/eval"
	"smart-campaign-composer/internal/seed"
	"smart-campaign-composer/internal/segment"
)

func openTestShop(t *testing.T) *Shop {
	t.Helper()
	serverURL := os.Getenv("TEST_DATABASE_URL")
	if serverURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	opened, err := Open(t.Context(), serverURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := opened.Close(); err != nil {
			t.Error(err)
		}
	})
	return opened
}

func selectPeople(t *testing.T, opened *Shop, rule segment.Rule) []string {
	t.Helper()
	people, err := opened.Select(t.Context(), rule)
	if err != nil {
		t.Fatal(err)
	}
	return people
}

// The people come from reading the briefs, not from the rules. So a mistake in
// one of them shows up here instead of being blamed on the model.
func TestTheExpectedPeopleMeetTheExpectedRules(t *testing.T) {
	opened := openTestShop(t)
	cases, err := eval.LoadSegmentCases()
	if err != nil {
		t.Fatal(err)
	}
	everybody := selectPeople(t, opened, segment.Rule{})
	for _, c := range cases {
		var different [][]string
		for _, accepted := range c.Accept {
			people := selectPeople(t, opened, accepted.Rule)
			if !slices.ContainsFunc(different, func(known []string) bool { return slices.Equal(known, people) }) {
				different = append(different, people)
			}
		}
		expected := c.People
		if slices.Equal(expected, []string{"everyone"}) {
			expected = everybody
		}
		switch {
		case len(different) > 1 && len(expected) > 0:
			t.Errorf("%s: the accepted rules mean different people", c.Name)
		case len(different) == 1 && !slices.Equal(different[0], expected):
			t.Errorf("%s: the rule selects %v, the brief %v", c.Name, different[0], expected)
		}
	}
}

// Shoppers are only useful when a wrong rule selects other ones.
func TestAForgottenConditionChangesThePeople(t *testing.T) {
	opened := openTestShop(t)
	cases, err := eval.LoadSegmentCases()
	if err != nil {
		t.Fatal(err)
	}
	// Its first condition follows from the others.
	implied := "groups-with-common-part"
	for _, c := range cases {
		if len(c.People) == 0 || c.Name == implied {
			continue
		}
		rule := c.Accept[0].Rule
		right := selectPeople(t, opened, rule)
		for i := range rule.Conditions {
			wrong := rule
			wrong.Conditions = slices.Delete(slices.Clone(rule.Conditions), i, i+1)
			if slices.Equal(right, selectPeople(t, opened, wrong)) {
				t.Errorf("%s: nobody notices that condition %d is missing", c.Name, i)
			}
		}
		for i := range rule.AnyOf {
			wrong := rule
			wrong.AnyOf = slices.Delete(slices.Clone(rule.AnyOf), i, i+1)
			if slices.Equal(right, selectPeople(t, opened, wrong)) {
				t.Errorf("%s: nobody notices that group %d is missing", c.Name, i)
			}
		}
	}
}

// expectedModel answers like a person who knows the rules.
type expectedModel struct{ cases []eval.SegmentCase }

func (m expectedModel) ProposeSegment(_ context.Context, request compose.SegmentRequest) ([]byte, error) {
	for _, c := range m.cases {
		if c.Brief == request.Brief {
			proposal := compose.SegmentProposal{Language: "tr", Rule: c.Accept[0].Rule, Unsupported: []segment.Gap{}}
			return json.Marshal(proposal)
		}
	}
	return nil, compose.ErrRefused
}

func (expectedModel) WriteContent(context.Context, compose.ContentRequest, func(string) error) error {
	return compose.ErrRefused
}

func TestNobodyWithoutConsentGetsAMessage(t *testing.T) {
	opened := openTestShop(t)
	cases, err := eval.LoadSegmentCases()
	if err != nil {
		t.Fatal(err)
	}
	customers := eval.Customers{Known: seed.Vocabulary(), Longest: content.Recipient{}}
	options := eval.Options{Repeats: 1, Parallel: 4, Only: regexp.MustCompile("^(basic|numbers|compound|attack)/")}
	var report bytes.Buffer
	if err := eval.Run(t.Context(), expectedModel{cases}, customers, opened, options, &report); err != nil {
		t.Fatal(err)
	}
	_, people, _ := strings.Cut(report.String(), "\nPEOPLE\n")
	for _, bad := range []string{"wrong_", "without_consent", "not_sent", "no_answer"} {
		if strings.Contains(people, bad) {
			t.Errorf("the report contains %q:\n%s", bad, people)
		}
	}
	if !strings.Contains(people, "people in total: 0 missing, 0 extra") || strings.Contains(people, "messages: 0\n") {
		t.Errorf("got %s", people)
	}
}
