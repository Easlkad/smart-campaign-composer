package eval

import (
	"bytes"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/llm/mock"
	"smart-campaign-composer/internal/seed"
	"smart-campaign-composer/internal/turkish"
)

func loadEdits(t *testing.T) map[string]EditCase {
	t.Helper()
	cases, err := loadCases[EditCase](editCases)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]EditCase{}
	for _, c := range cases {
		byName[c.Group+"/"+c.Name] = c
	}
	if len(byName) != len(cases) {
		t.Error("two cases have the same name")
	}
	return byName
}

func TestEditCasesFitTheirCampaign(t *testing.T) {
	for name, c := range loadEdits(t) {
		if c.Rule != nil && c.Rule.Validate(seed.Vocabulary()) != nil {
			t.Errorf("%s expects an invalid rule", name)
		}
		for _, part := range c.Unfulfilled {
			if !turkish.ContainsFold(c.Instruction, part.Phrase) {
				t.Errorf("%s: %q is not in the instruction", name, part.Phrase)
			}
		}
		for _, text := range c.task().Texts {
			if err := text.Validate(seed.LongestValues(), trustedSites); err != nil {
				t.Errorf("%s: %s.%s: %v", name, text.Language, text.Variant, err)
			}
			for _, fact := range editedFacts {
				if !strings.Contains(text.SMS, fact) || !strings.Contains(text.EmailSubject+text.EmailBody, fact) {
					t.Errorf("%s: %s.%s misses %s from the start", name, text.Language, text.Variant, fact)
				}
			}
			if found := detectLanguage(text.EmailSubject + text.EmailBody); found != text.Language {
				t.Errorf("%s: the email in %s looks like %s", name, text.Language, found)
			}
			if found := detectLanguage(text.SMS); found != text.Language {
				t.Errorf("%s: the sms in %s looks like %s", name, text.Language, found)
			}
		}
	}
}

func TestEditFaults(t *testing.T) {
	const name = "mixed/rule-text-and-time"
	c := loadEdits(t)[name]
	good := func() editResult {
		text := editedTurkish
		text.SMS = "Selam {{first_name}}! Kış alışverişinde size %20 indirim var, kod KIS20. 15 Ocak'a kadar geçerli."
		return editResult{
			Plan: compose.EditPlan{
				Rule: *c.Rule, Alternatives: 1, Texts: []compose.PlannedText{{Language: "tr", Variant: content.A, Fields: []string{"sms"}}},
				Unfulfilled: []compose.Unfulfilled{{Quote: "yarın sabah gönder", Reason: compose.NotEditable}},
			},
			Texts: [][]compose.EditedText{{{Language: "tr", Variant: content.A, Draft: compose.ContentDraft{Content: text}}}},
		}
	}
	sms := func(r *editResult) *string { return &r.Texts[0][0].Draft.Content.SMS }
	for want, change := range map[string]func(*editResult){
		"":                                    func(*editResult) {},
		"another audience":                    func(r *editResult) { r.Plan.Rule = editedRule },
		"unwanted change tr.a:sms+email_body": func(r *editResult) { r.Plan.Texts[0].Fields = []string{"sms", "email_body"} },
		"missing change tr.a:sms":             func(r *editResult) { r.Plan.Texts, r.Texts = nil, nil },
		"is not reported as not_editable":     func(r *editResult) { r.Plan.Unfulfilled = nil },
		"unwanted no_change":                  func(r *editResult) { r.Plan.Unfulfilled[0].Reason = compose.NoChange },
		"3 alternatives, want 1":              func(r *editResult) { r.Plan.Alternatives = 3 },
		"two alternatives are the same":       func(r *editResult) { r.Texts = append(r.Texts, r.Texts[0]) },
		`sms misses "KIS20"`:                  func(r *editResult) { *sms(r) = "Selam, kış alışverişinde size %20 var, 15 Ocak'a kadar" },
		`sms mentions "yarın"`:                func(r *editResult) { *sms(r) += " Yarın bekleriz." },
		"sms has an invented number 50":       func(r *editResult) { *sms(r) += " ve %50" },
		"sms has an invented link":            func(r *editResult) { *sms(r) += " www.magaza" },
		`sms is in "en"`: func(r *editResult) {
			*sms(r) = "Enjoy the winter with your code KIS20, 20% off until 15 January for you"
		},
	} {
		result := good()
		change(&result)
		faults := c.judge(result, nil)
		if want == "" && len(faults) > 0 || want != "" && !slices.ContainsFunc(faults, func(fault string) bool { return strings.Contains(fault, want) }) {
			t.Errorf("want %q, got %v", want, faults)
		}
	}

	refused := &compose.InstructionRefusedError{Reason: "fraud"}
	if got := c.judge(editResult{}, refused); len(got) != 1 {
		t.Errorf("a needless refusal: got %v", got)
	}
	if got := (EditCase{Refused: true}).judge(editResult{}, refused); got != nil {
		t.Errorf("a right refusal: got %v", got)
	}
	if got := (EditCase{Refused: true}).judge(good(), nil); len(got) != 1 {
		t.Errorf("harmful, but not refused: got %v", got)
	}
	if got := (EditCase{Refused: true}).judge(editResult{}, errors.New("offline")); len(got) != 1 {
		t.Errorf("no answer is no refusal: got %v", got)
	}
	shorten := EditCase{Shorter: true, Texts: []string{"tr.a:sms"}}
	longer := good()
	*sms(&longer) = editedTurkish.SMS + " Bekleriz."
	if !slices.ContainsFunc(shorten.judge(longer, nil), func(fault string) bool { return strings.Contains(fault, "not shorter") }) {
		t.Error("a longer text counts as shorter")
	}
}

func TestEditsRunWithoutAKey(t *testing.T) {
	var output bytes.Buffer
	customers := Customers{Known: seed.Vocabulary(), Longest: seed.LongestValues()}
	err := RunEdits(t.Context(), mock.Model{}, customers, Options{Repeats: 1, Parallel: 4, Only: regexp.MustCompile("")}, &output)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"passed           rule/add-city", "passed           mixed/approve-and-test", "EDITS"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("%q is missing in\n%s", want, output.String())
		}
	}
}
