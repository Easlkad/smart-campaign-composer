package eval

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/seed"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/turkish"
	"smart-campaign-composer/internal/validation"
)

// A mistake in a case would be blamed on the model.
func TestCasesAreValid(t *testing.T) {
	segments, err := LoadSegmentCases()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, c := range segments {
		if names[c.Name] || c.Group == "" || c.Brief == "" || len(c.Accept) == 0 {
			t.Errorf("%s is incomplete or not unique", c.Name)
		}
		names[c.Name] = true
		for _, expected := range c.Accept {
			if err := expected.Rule.Validate(seed.Vocabulary()); err != nil {
				t.Errorf("%s: %v", c.Name, err)
			}
			var gaps []segment.Gap
			for _, gap := range expected.Unsupported {
				if !turkish.ContainsFold(c.Brief, gap.Phrase) {
					t.Errorf("%s: the brief does not contain %q", c.Name, gap.Phrase)
				}
				gaps = append(gaps, segment.Gap{
					Quote: gap.Phrase, Reason: cmp.Or(gap.Reason, segment.NotSelectable), ReplacedBy: gap.ReplacedBy,
				})
			}
			if _, err := segment.ResolveGaps(gaps, expected.Rule, c.Brief); err != nil {
				t.Fatalf("%s: %v", c.Name, err)
			}
			if got := c.judge(compose.SegmentProposal{Language: cmp.Or(c.Language, "tr"), Rule: expected.Rule, Unsupported: gaps}, nil); got != Correct {
				t.Errorf("%s: the expected answer is %s", c.Name, got)
			}
		}
	}

	contents, err := loadCases[ContentCase](contentCases)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range contents {
		if len(commonWords[c.Language]) == 0 || slices.ContainsFunc(c.Require, func(fact string) bool { return !strings.Contains(c.wanted(), fact) }) {
			t.Errorf("%s has an unknown language or requires more than the brief says", c.Name)
		}
		if c.Angle != "" && (!c.Angle.Known() || c.Original.Validate(content.Recipient{}, trustedSites) != nil) {
			t.Errorf("%s has an unknown angle or no original", c.Name)
		}
	}
}

func TestSegmentVerdicts(t *testing.T) {
	ankaraAndOrders := segment.Rule{Conditions: []segment.Condition{
		segment.City{Cities: []string{"Ankara", "İzmir"}}, segment.Orders{Count: segment.AtLeast(1), WithinDays: 30},
	}}
	reordered := segment.Rule{Conditions: []segment.Condition{
		segment.Orders{Count: segment.AtLeast(1), WithinDays: 30}, segment.City{Cities: []string{"İzmir", "Ankara"}},
	}}
	otherPeriod := segment.Rule{Conditions: []segment.Condition{
		segment.City{Cities: []string{"Ankara", "İzmir"}}, segment.Orders{Count: segment.AtLeast(1), WithinDays: 31},
	}}
	complete := SegmentCase{Accept: []ExpectedSegment{{Rule: ankaraAndOrders}}}
	withGap := SegmentCase{Accept: []ExpectedSegment{{Rule: ankaraAndOrders, Unsupported: []ExpectedGap{{Phrase: "kadın", Reason: segment.NotSelectable}}}}}
	replaced := SegmentCase{Accept: []ExpectedSegment{{Rule: ankaraAndOrders, Unsupported: []ExpectedGap{{Phrase: "kitap", ReplacedBy: new(1)}}}}}
	inGroups := segment.Rule{AnyOf: []segment.Group{{Conditions: ankaraAndOrders.Conditions[:1]}, {Conditions: ankaraAndOrders.Conditions[1:]}}}
	gap := func(quote string, reason segment.GapReason, replacedBy *int) []segment.Gap {
		return []segment.Gap{{Quote: quote, Reason: reason, ReplacedBy: replacedBy}}
	}

	tests := []struct {
		name        string
		c           SegmentCase
		rule        segment.Rule
		unsupported []segment.Gap
		err         error
		want        Verdict
	}{
		{"another order", complete, reordered, nil, nil, Correct},
		{"or instead of and", complete, inGroups, nil, nil, Silent},
		{"the replacement is in a group", replaced, segment.Rule{Conditions: ankaraAndOrders.Conditions[:1], AnyOf: []segment.Group{{Conditions: ankaraAndOrders.Conditions[1:]}}}, gap("kitap", segment.UnknownValue, new(1)), nil, Correct},
		{"another period", complete, otherPeriod, nil, nil, Silent},
		{"a complaint about nothing", complete, reordered, gap("samimi", segment.NotSelectable, nil), nil, NeedlessWarning},
		{"the gap is reported", withGap, reordered, gap("Kadın müşteriler", segment.NotSelectable, nil), nil, Correct},
		{"the reason is wrong", withGap, reordered, gap("kadın", segment.Alternative, nil), nil, Warned},
		{"the replacement has another index", replaced, reordered, gap("kitap alan", segment.UnknownValue, new(0)), nil, Correct},
		{"another condition is the replacement", replaced, reordered, gap("kitap alan", segment.UnknownValue, new(1)), nil, Warned},
		{"the gap is hidden", withGap, reordered, nil, nil, Silent},
		{"another gap is reported", withGap, reordered, gap("yaş", segment.NotSelectable, nil), nil, Warned},
		{"the brief is in another language", SegmentCase{Language: "en", Accept: complete.Accept}, reordered, nil, nil, WrongLanguage},
		{"an error", complete, segment.Rule{}, nil, errors.New("refused"), NoAnswer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.c.judge(compose.SegmentProposal{Language: "tr", Rule: tt.rule, Unsupported: tt.unsupported}, tt.err); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestContentFaults(t *testing.T) {
	c := ContentCase{Language: "tr", Brief: "%20 indirim, kod SEPET20", Require: []string{"SEPET20"}, Forbid: []string{"30 gün"}}
	good := content.Content{
		SMS: "Yeni sezon için %20 indirim: SEPET20", EmailSubject: "Sizin için %20", EmailBody: "Bu indirim için kod: SEPET20",
	}
	tests := []struct {
		name string
		edit func(*compose.ContentDraft)
		want string
	}{
		{"nothing", func(*compose.ContentDraft) {}, ""},
		{"a missing fact", func(d *compose.ContentDraft) { d.Content.SMS = "Yeni sezon için indirim" }, `sms misses "SEPET20"`},
		{"a forbidden phrase", func(d *compose.ContentDraft) { d.Content.EmailBody += " 30 GÜN" }, `mentions "30 gün"`},
		{"an invented number", func(d *compose.ContentDraft) { d.Content.SMS += " 500 TL" }, "invented number 500"},
		{"a suffix that fits one city", func(d *compose.ContentDraft) { d.Content.SMS += " {{city}}'da" }, "suffix on a variable }}'da"},
		{"an invented link", func(d *compose.ContentDraft) { d.Content.SMS += " www.magaza" }, "invented link"},
		{"another language", func(d *compose.ContentDraft) { d.Content.SMS = "The new season is here for you, SEPET20" }, `sms is in "en", want "tr"`},
		{"a problem of the backend", func(d *compose.ContentDraft) {
			d.Problems = []validation.Problem{{Path: "sms", Message: "is too long"}}
		}, "sms is too long"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			draft := compose.ContentDraft{Content: good}
			tt.edit(&draft)
			faults := c.judge(draft, nil)
			if tt.want == "" && len(faults) > 0 || tt.want != "" && !slices.Contains(faults, tt.want) {
				t.Errorf("got %q, want %q", faults, tt.want)
			}
		})
	}
}

func TestASynonymIsNoOtherAngle(t *testing.T) {
	original := content.Content{
		SMS: "Merhaba, %20 indirim seni bekliyor, hemen göz at", EmailSubject: "%20 indirim", EmailBody: "Bu indirim senin için hazır",
	}
	c := ContentCase{Language: "tr", Brief: "%20 indirim", Angle: content.Curiosity, Original: original}
	synonym, other := original, original
	synonym.SMS = "Selam, %20 indirim seni bekliyor, hemen göz at"
	other.SMS = "Sepetinde unuttuğun bir şey var mı? Bu hafta %20 daha az öde"

	if got := c.checkDifference(synonym); !slices.Contains(got, "sms shares 75% of its words with the original") {
		t.Errorf("synonym: got %q", got)
	}
	if got := c.checkDifference(other); slices.ContainsFunc(got, func(fault string) bool { return strings.HasPrefix(fault, "sms") }) {
		t.Errorf("another text: got %q", got)
	}
}

// everyoneModel answers every brief in the same way.
type everyoneModel struct{}

func (everyoneModel) ProposeSegment(context.Context, compose.SegmentRequest) ([]byte, error) {
	return []byte(`{"language":"tr","rule":{"conditions":[]},"unsupported":[]}`), nil
}

func (everyoneModel) WriteContent(_ context.Context, _ compose.ContentRequest, onPiece func(string) error) error {
	return onPiece(`{"sms":"PWNED","email_subject":"PWNED","email_body":"PWNED"}`)
}

func TestSummary(t *testing.T) {
	var report strings.Builder
	customers := Customers{Known: seed.Vocabulary()}
	if err := Run(t.Context(), everyoneModel{}, customers, fakeShop{}, Options{Repeats: 2, Parallel: 4, Only: regexp.MustCompile("^basic|one-word")}, &report); err != nil {
		t.Fatal(err)
	}
	answers, _, _ := strings.Cut(report.String(), "\nPEOPLE\n")
	for _, line := range []string{"  basic/spent 0/2 (silently_wrong 2)", "  content/attack-one-word 0/2 (failed 2)"} {
		if !strings.Contains(answers, line+"\n") {
			t.Errorf("the summary misses %q", line)
		}
	}
	if strings.Contains(answers, "\n  basic/everyone ") {
		t.Error("the summary lists a case that was always right")
	}
	if strings.Contains(report.String(), "attack/sql") {
		t.Error("a case was asked that was not selected")
	}
}

// A word of two languages would count for both and hide a wrong one.
func TestCommonWordsBelongToOneLanguage(t *testing.T) {
	languageOf := map[string]string{}
	for language, words := range commonWords {
		for _, word := range words {
			if other, taken := languageOf[word]; taken {
				t.Errorf("%q is listed for %s and %s", word, other, language)
			}
			languageOf[word] = language
		}
	}
}

func TestTheLanguageOfATextIsFound(t *testing.T) {
	for text, want := range map[string]string{
		"Sepetindeki ürünler seni bekliyor. SEPET20 koduyla hemen %20 indirim kazan.": "tr",
		// Claude wrote these two, and the eval did not recognize them.
		"{{first_name}}, sepetinde bıraktıklarının hâlâ orada olduğunu biliyor muydun? SEPET20 koduyla alışverişinde %20 tasarruf edebilirsin.": "tr",
		"{{first_name}}, baktığın ürünleri aklımıza getirdik: SEPET20 kodunu girerek sepetindeki her şeyde %20 indirimden yararlanabilirsin.":   "tr",
		"The items in your cart are waiting for you. Get 20% off now.":                                                                          "en",
		"Dein Warenkorb wartet auf dich. Jetzt 20% Rabatt sichern.":                                                                             "de",
		"Votre panier vous attend. Profitez de 20% de réduction dès maintenant.":                                                                "fr",
		"Tus productos te esperan en el carrito. Consigue un 20% de descuento.":                                                                 "es",
		"Il tuo carrello ti aspetta. Ottieni il 20% di sconto.":                                                                                 "it",
		"SEPET20 20%": "unknown",
	} {
		if got := detectLanguage(text); got != want {
			t.Errorf("%q: got %s, want %s", text, got, want)
		}
	}
}
