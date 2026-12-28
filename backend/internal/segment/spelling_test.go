package segment

import (
	"reflect"
	"testing"
)

func TestWithKnownSpelling(t *testing.T) {
	rule := Rule{Conditions: []Condition{
		City{Cities: []string{"istanbul", "Atlantis"}},
		Carts{Count: AtLeast(1), WithinDays: 30, Category: "AYAKKABI"},
		Orders{Count: AtMost(0), WithinDays: 30},
	}}
	want := Rule{Conditions: []Condition{
		City{Cities: []string{"İstanbul", "Atlantis"}},
		Carts{Count: AtLeast(1), WithinDays: 30, Category: "Ayakkabı"},
		Orders{Count: AtMost(0), WithinDays: 30},
	}}

	got := rule.WithKnownSpelling(testVocabulary)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
