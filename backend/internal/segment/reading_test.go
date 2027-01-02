package segment

import (
	"reflect"
	"testing"
)

var (
	izmir  = City{Cities: []string{"İzmir"}}
	buyer  = Orders{Count: AtLeast(3), WithinDays: 90}
	member = Membership{Days: AtLeast(731)}
)

func TestReadingsOfAnOr(t *testing.T) {
	groups := []Group{{Conditions: []Condition{buyer}}, {Conditions: []Condition{member}}}
	overlaps := []Overlap{
		{Meets: []bool{true, false, false}, Customers: 1000},
		{Meets: []bool{true, true, false}, Customers: 100},
		{Meets: []bool{true, true, true}, Customers: 10},
		{Meets: []bool{false, false, true}, Customers: 1},
		{Meets: []bool{false, true, false}, Customers: 10000},
		{Meets: []bool{false, false, false}, Customers: 5000},
	}

	rule := Rule{Conditions: []Condition{izmir}, AnyOf: groups}
	want := []Reading{
		{Rule: rule, Total: 110, Groups: []int{110, 10}},
		{
			Rule:  Rule{Conditions: []Condition{}, AnyOf: []Group{{Conditions: []Condition{izmir, buyer}}, groups[1]}},
			Total: 111, Groups: []int{110, 11},
		},
		{
			Rule:  Rule{Conditions: []Condition{}, AnyOf: []Group{{Conditions: []Condition{izmir}}, groups[0], groups[1]}},
			Total: 11111, Groups: []int{1110, 10110, 11},
		},
	}
	if got := rule.Readings(overlaps); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestOneGroupHasNoReadingInBetween(t *testing.T) {
	rule := Rule{Conditions: []Condition{izmir}, AnyOf: []Group{{Conditions: []Condition{buyer}}}}
	if got := rule.Readings(nil); len(got) != 2 {
		t.Errorf("got %d readings, want 2", len(got))
	}
}

func TestAnOrWithoutSharedConditionsHasOneReading(t *testing.T) {
	rule := Rule{Conditions: []Condition{}, AnyOf: []Group{{Conditions: []Condition{buyer}}, {Conditions: []Condition{member}}}}
	// Every customer meets a list without conditions.
	overlaps := []Overlap{{Meets: []bool{true, true, false}, Customers: 2}, {Meets: []bool{true, false, false}, Customers: 7}}

	want := []Reading{{Rule: rule, Total: 2, Groups: []int{2, 0}}}
	if got := rule.Readings(overlaps); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := (Rule{Conditions: []Condition{izmir}}).Readings(nil); len(got) != 0 {
		t.Errorf("a rule without an or has %d readings", len(got))
	}
}
