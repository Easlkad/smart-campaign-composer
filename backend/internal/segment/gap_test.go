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
		{"a wish for a language", MessageLanguage, new(0), NoEffect},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A claim about the effect must not survive.
			gap := Gap{Quote: "x", Reason: tt.reason, ReplacedBy: tt.replacedBy, Effect: "harmless"}
			got, err := ResolveGaps([]Gap{gap}, rule, "brief")
			if err != nil {
				t.Fatal(err)
			}
			if got[0].Effect != tt.want {
				t.Errorf("got %s, want %s", got[0].Effect, tt.want)
			}
		})
	}
}

// "Women or customers in Ankara" without the women are fewer customers, while
// "women in Ankara" without "women" are more.
func TestNothingIsClaimedAboutAPartOfAnOr(t *testing.T) {
	ankara := Rule{Conditions: []Condition{City{Cities: []string{"Ankara"}}}}
	gap := Gap{Quote: "kadın", Reason: NotSelectable}
	for brief, want := range map[string]GapEffect{
		"Ankara'daki kadın müşterilere":     Wider,
		"Kadın veya Ankara'daki müşteriler": Unclear,
		"KADIN YA DA ANKARA":                Unclear,
		"Kadın yada Ankara'daki müşteriler": Unclear,
		"Kadın ya  da Ankara'dakiler":       Unclear,
		"Women or customers in Ankara":      Unclear,
		"Women for Ankara":                  Wider,
	} {
		got, err := ResolveGaps([]Gap{gap}, ankara, brief)
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Effect != want {
			t.Errorf("%s: got %s, want %s", brief, got[0].Effect, want)
		}
	}
}

func TestAGapPointsIntoAGroup(t *testing.T) {
	rule := Rule{Conditions: []Condition{City{Cities: []string{"Ankara"}}}, AnyOf: []Group{
		{Conditions: []Condition{Membership{Days: AtMost(7)}}},
		{Conditions: []Condition{Orders{Count: AtMost(0), WithinDays: 30}}},
	}}
	got, err := ResolveGaps([]Gap{{Quote: "kitap", Reason: UnknownValue, ReplacedBy: new(2)}}, rule, "")
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Effect != Narrower {
		t.Errorf("got %s, want the effect of the orders", got[0].Effect)
	}
	if _, err := ResolveGaps([]Gap{{Quote: "kitap", Reason: UnknownValue, ReplacedBy: new(3)}}, rule, ""); err == nil {
		t.Error("a condition that does not exist was accepted")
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
		if _, err := ResolveGaps([]Gap{gap}, rule, ""); !errors.As(err, &invalid) {
			t.Errorf("%s: got error %v", name, err)
		}
	}
}

func TestAWishForALanguageIsNoAccident(t *testing.T) {
	wish := Gap{Quote: "İngilizce olsun", Reason: MessageLanguage, Effect: NoEffect}
	age := Gap{Quote: "gençler", Reason: NotSelectable}
	ankara := Rule{Conditions: []Condition{City{Cities: []string{"Ankara"}}}}
	for name, tt := range map[string]struct {
		rule Rule
		gaps []Gap
		want bool
	}{
		"everybody was meant":      {Rule{}, nil, false},
		"with a wish":              {Rule{}, []Gap{wish}, false},
		"the audience is missing":  {Rule{}, []Gap{wish, age}, true},
		"there is still an answer": {ankara, []Gap{age}, false},
	} {
		if got := SelectsEveryoneByAccident(tt.rule, tt.gaps); got != tt.want {
			t.Errorf("%s: got %t", name, got)
		}
	}
	if got := UncheckGaps([]Gap{wish}); got[0] != wish {
		t.Errorf("an edited rule changed the wish to %+v", got[0])
	}
}

func TestUncheckedGapsClaimNothing(t *testing.T) {
	before := []Gap{{Quote: "kitap", Reason: UnknownValue, ReplacedBy: new(4), Effect: Wider}}
	want := Gap{Quote: "kitap", Reason: UnknownValue, Effect: Unchecked}

	// The edited rule no longer has the condition that the gap refers to.
	got, err := ResolveGaps(UncheckGaps(before), Rule{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != want {
		t.Errorf("got %+v, want %+v", got[0], want)
	}
}
