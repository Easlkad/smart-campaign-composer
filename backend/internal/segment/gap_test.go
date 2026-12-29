package segment

import (
	"errors"
	"testing"

	"smart-campaign-composer/internal/validation"
)

func TestGapEffects(t *testing.T) {
	rule := Rule{Conditions: []Condition{
		City{Cities: []string{"İstanbul"}},
		Orders{Count: AtLeast(1), WithinDays: 60},
		Orders{Count: AtMost(0), WithinDays: 60},
		Orders{Count: Range{Min: new(int64(1)), Max: new(int64(3))}, WithinDays: 60},
		TotalSpent{AmountTRY: AtMost(100), WithinDays: 60},
		Membership{Days: AtLeast(30)},
	}}
	tests := []struct {
		name       string
		reason     GapReason
		replacedBy *int
		want       GapEffect
	}{
		{"left out", NotSelectable, nil, Wider},
		{"an alternative left out", Alternative, nil, Unclear},
		{"a district became its city", UnknownValue, new(0), Wider},
		{"bought a book became bought anything", UnknownValue, new(1), Wider},
		{"bought no book became bought nothing", UnknownValue, new(2), Narrower},
		{"one to three books became one to three orders", UnknownValue, new(3), Unclear},
		{"spent little on books became spent little", UnknownValue, new(4), Narrower},
		{"membership", NotSelectable, new(5), Unclear},
		{"not about customers", Instruction, nil, NoEffect},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A claim about the effect must not survive.
			gap := Gap{Quote: "x", Reason: tt.reason, ReplacedBy: tt.replacedBy, Effect: "harmless"}
			got, err := ResolveGaps([]Gap{gap}, rule)
			if err != nil {
				t.Fatal(err)
			}
			if got[0].Effect != tt.want {
				t.Errorf("got %s, want %s", got[0].Effect, tt.want)
			}
		})
	}
}

func TestInvalidGaps(t *testing.T) {
	rule := Rule{Conditions: []Condition{City{Cities: []string{"İstanbul"}}}}
	for name, gap := range map[string]Gap{
		"no quote":           {Quote: " ", Reason: Alternative},
		"unknown reason":     {Quote: "x", Reason: "because"},
		"no such condition":  {Quote: "x", Reason: Alternative, ReplacedBy: new(1)},
		"negative condition": {Quote: "x", Reason: Alternative, ReplacedBy: new(-1)},
	} {
		var invalid *validation.Error
		if _, err := ResolveGaps([]Gap{gap}, rule); !errors.As(err, &invalid) {
			t.Errorf("%s: got error %v", name, err)
		}
	}
}

func TestUncheckedGapsClaimNothing(t *testing.T) {
	before := []Gap{{Quote: "kitap", Reason: UnknownValue, ReplacedBy: new(4), Effect: Wider}}
	want := Gap{Quote: "kitap", Reason: UnknownValue, Effect: Unchecked}

	// The edited rule no longer has the condition that the gap refers to.
	got, err := ResolveGaps(UncheckGaps(before), Rule{})
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != want {
		t.Errorf("got %+v, want %+v", got[0], want)
	}
}
