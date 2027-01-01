package segment

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"smart-campaign-composer/internal/validation"
)

var testVocabulary = Vocabulary{
	Cities:     []string{"İstanbul", "Ankara"},
	Categories: []string{"Ayakkabı"},
}

func TestRuleKeepsItsMeaningInJSON(t *testing.T) {
	rule := Rule{Conditions: []Condition{
		City{Cities: []string{"İstanbul", "Ankara"}},
		Carts{Count: AtLeast(1), WithinDays: 30},
		Orders{Count: AtMost(0), WithinDays: 30, Category: "Ayakkabı"},
		TotalSpent{AmountTRY: AtLeast(1000), WithinDays: 90},
		Membership{Days: AtMost(365)},
	}}

	encoded, err := json.Marshal(rule)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var decoded Rule
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode %s: %v", encoded, err)
	}
	if !reflect.DeepEqual(decoded, rule) {
		t.Errorf("got %+v, want %+v", decoded, rule)
	}
	if err := decoded.Validate(testVocabulary); err != nil {
		t.Errorf("rule should be valid: %v", err)
	}
}

func TestGroupsKeepTheirMeaningInJSON(t *testing.T) {
	rule := Rule{Conditions: []Condition{City{Cities: []string{"Ankara"}}}, AnyOf: []Group{
		{Conditions: []Condition{Membership{Days: AtMost(7)}}},
		{Conditions: []Condition{Carts{Count: AtLeast(1), WithinDays: 30}, Orders{Count: AtMost(0), WithinDays: 30}}},
	}}
	encoded, err := json.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Rule
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode %s: %v", encoded, err)
	}
	if !reflect.DeepEqual(decoded, rule) {
		t.Errorf("got %+v, want %+v", decoded, rule)
	}
	if err := decoded.Validate(testVocabulary); err != nil {
		t.Errorf("rule should be valid: %v", err)
	}
}

// Saved campaigns have rules without groups, and must stay as they are.
func TestARuleWithoutGroupsLooksAsBefore(t *testing.T) {
	const ankara = `{"conditions":[{"cities":["Ankara"],"type":"city"}]}`
	for name, input := range map[string]string{
		"no groups":    ankara,
		"empty groups": `{"conditions":[{"cities":["Ankara"],"type":"city"}],"any_of":[]}`,
		"one group":    `{"conditions":[],"any_of":[{"conditions":[{"cities":["Ankara"],"type":"city"}]}]}`,
	} {
		var rule Rule
		if err := json.Unmarshal([]byte(input), &rule); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, _ := json.Marshal(rule); string(got) != ankara {
			t.Errorf("%s: got %s", name, got)
		}
	}
}

func TestRuleRejectsUnexpectedJSON(t *testing.T) {
	tests := map[string]string{
		"missing conditions":       `{}`,
		"null conditions":          `{"conditions":null}`,
		"unknown rule field":       `{"conditions":[],"sql":"DROP TABLE customers"}`,
		"missing type":             `{"conditions":[{"cities":["Ankara"]}]}`,
		"unknown type":             `{"conditions":[{"type":"raw_sql","query":"1=1"}]}`,
		"unknown field":            `{"conditions":[{"type":"city","cities":["Ankara"],"or":true}]}`,
		"field of another type":    `{"conditions":[{"type":"city","within_days":30}]}`,
		"unknown field of a group": `{"conditions":[],"any_of":[{"conditions":[],"not":true}]}`,
		"group without conditions": `{"conditions":[],"any_of":[{}]}`,
		"unknown type in a group":  `{"conditions":[],"any_of":[{"conditions":[{"type":"raw_sql"}]}]}`,
		"condition not an object":  `{"conditions":["city"]}`,
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			var rule Rule
			if err := json.Unmarshal([]byte(input), &rule); err == nil {
				t.Errorf("accepted %s as %+v", input, rule)
			}
		})
	}
}

func TestEmptyConditionsSelectEveryone(t *testing.T) {
	var rule Rule
	if err := json.Unmarshal([]byte(`{"conditions":[]}`), &rule); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if err := rule.Validate(testVocabulary); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestValidateReportsProblems(t *testing.T) {
	reversed := Range{Min: AtLeast(5).Min, Max: AtMost(1).Max}

	tests := []struct {
		name      string
		condition Condition
		wantPath  string
	}{
		{"no cities", City{}, "conditions[0].cities"},
		{"unknown city", City{Cities: []string{"Ankara", "Atlantis"}}, "conditions[0].cities[1]"},
		{"unknown category", Orders{Count: AtLeast(1), WithinDays: 30, Category: "Araba"}, "conditions[0].category"},
		{"no time window", Carts{Count: AtLeast(1)}, "conditions[0].within_days"},
		{"time window too long", Carts{Count: AtLeast(1), WithinDays: maxDays + 1}, "conditions[0].within_days"},
		{"range without bounds", Membership{}, "conditions[0].days"},
		{"negative bound", Membership{Days: AtLeast(-1)}, "conditions[0].days"},
		{"bound too large", TotalSpent{AmountTRY: AtLeast(maxAmountTRY + 1), WithinDays: 30}, "conditions[0].amount_try"},
		{"reversed range", Orders{Count: reversed, WithinDays: 30}, "conditions[0].count"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Rule{Conditions: []Condition{tt.condition}}.Validate(testVocabulary)
			assertProblemPaths(t, err, tt.wantPath)
		})
	}
}

func TestValidateReportsEveryProblemAtOnce(t *testing.T) {
	rule := Rule{Conditions: []Condition{City{}, Membership{}}}

	assertProblemPaths(t, rule.Validate(testVocabulary), "conditions[0].cities", "conditions[1].days")
}

func TestValidateChecksGroups(t *testing.T) {
	member := Group{Conditions: []Condition{Membership{Days: AtMost(7)}}}
	unknown := Group{Conditions: []Condition{Membership{Days: AtMost(7)}, City{Cities: []string{"Atlantis"}}}}
	half := Group{Conditions: slices.Repeat(member.Conditions, maxConditions/2)}

	assertProblemPaths(t, Rule{AnyOf: []Group{member, unknown}}.Validate(testVocabulary), "any_of[1].conditions[1].cities[0]")
	// Everybody would meet an empty group.
	assertProblemPaths(t, Rule{AnyOf: []Group{member, {}}}.Validate(testVocabulary), "any_of[1].conditions")
	assertProblemPaths(t, Rule{Conditions: member.Conditions, AnyOf: []Group{half, half}}.Validate(testVocabulary), "conditions")
}

func TestValidateLimitsTheNumberOfConditions(t *testing.T) {
	conditions := slices.Repeat([]Condition{City{Cities: []string{"Ankara"}}}, maxConditions+1)

	assertProblemPaths(t, Rule{Conditions: conditions}.Validate(testVocabulary), "conditions")
}

func assertProblemPaths(t *testing.T, err error, want ...string) {
	t.Helper()
	var validationError *validation.Error
	if !errors.As(err, &validationError) {
		t.Fatalf("got error %v, want a validation.Error", err)
	}
	var got []string
	for _, problem := range validationError.Problems {
		got = append(got, problem.Path)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got problems at %v, want %v", got, want)
	}
}

func TestRulesAreEqualInAnyOrder(t *testing.T) {
	rule := func(conditions ...Condition) Rule { return Rule{Conditions: conditions} }
	orders := Orders{Count: AtLeast(1), WithinDays: 30}
	ankara := []Condition{City{Cities: []string{"Ankara"}}}
	member := []Condition{Membership{Days: AtMost(7)}}

	tests := []struct {
		name string
		a, b Rule
		want bool
	}{
		{"nobody is left out", Rule{}, rule(), true},
		{"another order", rule(City{Cities: []string{"Ankara", "İzmir"}}, orders), rule(orders, City{Cities: []string{"İzmir", "Ankara"}}), true},
		{"another number", rule(orders), rule(Orders{Count: AtLeast(1), WithinDays: 31}), false},
		{"another type", rule(orders), rule(Carts(orders)), false},
		{"one condition more", rule(orders), rule(orders, Membership{Days: AtLeast(1)}), false},
		{"groups in another order", Rule{AnyOf: []Group{{rule(orders).Conditions}, {member}}}, Rule{AnyOf: []Group{{member}, {rule(orders).Conditions}}}, true},
		{"a shared condition inside the groups",
			Rule{Conditions: ankara, AnyOf: []Group{{rule(orders).Conditions}, {member}}},
			Rule{AnyOf: []Group{{append(rule(orders).Conditions, ankara...)}, {append(rule(ankara...).Conditions[:1:1], member...)}}}, true},
		{"or instead of and", Rule{AnyOf: []Group{{ankara}, {member}}}, rule(ankara[0], member[0]), false},
		{"one group more", Rule{AnyOf: []Group{{ankara}, {member}}}, Rule{AnyOf: []Group{{ankara}, {member}, {rule(orders).Conditions}}}, false},
		{"another bound", rule(Membership{Days: AtLeast(1)}), rule(Membership{Days: AtMost(1)}), false},
	}
	for _, tt := range tests {
		if got := tt.a.Equal(tt.b); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
