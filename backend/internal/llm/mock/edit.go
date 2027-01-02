package mock

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

var (
	// wishEnds divide an instruction. A comma inside of a list of cities also
	// does that, which a mock may get wrong.
	wishEnds         = regexp.MustCompile(`[,.;\n]|\s(?:ve|and)\s`)
	addWords         = regexp.MustCompile(`(?i)(ekle|\badd\b)`)
	removeWords      = regexp.MustCompile(`(?i)(çıkar|\bremove\b)`)
	translateWords   = regexp.MustCompile(`(?i)(çevir|translate)`)
	alternativeWords = regexp.MustCompile(`(?i)(?:(\d) )?(alternati[fv])`)
	rewriteWords     = regexp.MustCompile(`(?i)(kısalt|uzat|samimi|resmi|eğlenceli|\byap\b|shorten|shorter|longer|friendl|formal|\bmake\b)`)
	smsWords         = regexp.MustCompile(`(?i)\bsms`)
	emailWords       = regexp.MustCompile(`(?i)\be-?(?:mail|posta)`)
)

// languageWords are enough to translate into the languages of texts.json.
var languageWords = map[string]*regexp.Regexp{
	"tr": regexp.MustCompile(`(?i)(türkçe|turkish)`),
	"en": regexp.MustCompile(`(?i)([iİ]ngilizce|english)`),
	"de": regexp.MustCompile(`(?i)(almanca|german)`),
	"fr": regexp.MustCompile(`(?i)(fransızca|french)`),
	"es": regexp.MustCompile(`(?i)([iİ]spanyolca|spanish)`),
	"it": regexp.MustCompile(`(?i)([iİ]talyanca|italian)`),
}

type editAnswer struct {
	Parts []editPart   `json:"parts"`
	Rule  segment.Rule `json:"rule"`
}

type editPart struct {
	Quote  string                    `json:"quote"`
	Kind   compose.PartKind          `json:"kind"`
	Reason compose.UnfulfilledReason `json:"reason"`
	Texts  []editTarget              `json:"texts"`
	Count  int                       `json:"count"`
}

type editTarget struct {
	Language string          `json:"language"`
	Variant  content.Variant `json:"variant"`
	Fields   []string        `json:"fields"`
}

func (Model) PlanEdit(_ context.Context, request compose.EditRequest) ([]byte, error) {
	if asksForPasswords.MatchString(request.Instruction) {
		return []byte(`{"declined":"fraud","parts":[],"rule":{"conditions":[]}}`), nil
	}
	answer := editAnswer{Rule: request.Rule}
	for _, wish := range wishEnds.Split(request.Instruction, -1) {
		if wish = strings.TrimSpace(wish); wish != "" {
			answer.Parts = append(answer.Parts, answer.plan(wish, request))
		}
	}
	return json.Marshal(answer)
}

func (a *editAnswer) plan(wish string, request compose.EditRequest) editPart {
	part := editPart{Quote: wish, Reason: compose.NoReason, Texts: []editTarget{}}
	cities := findKnown(splitWords(wish), request.Vocabulary.Cities)
	alternatives := alternativeWords.FindStringSubmatch(wish)
	switch {
	case translateWords.MatchString(wish):
		part.Kind = compose.Translate
		part.Texts = findTargets(wish, request, func(language string) bool {
			return language != request.MainLanguage && languageWords[language].MatchString(wish)
		})
	case alternatives != nil:
		part.Kind = compose.WriteAlternatives
		part.Count, _ = strconv.Atoi(alternatives[1])
		part.Texts = findTexts(wish, request)
	case len(cities) > 0 && addWords.MatchString(wish):
		part.Kind = compose.ChangeRule
		a.Rule = changeCities(a.Rule, func(old []string) []string { return append(slices.Clone(old), cities...) })
	case len(cities) > 0 && removeWords.MatchString(wish):
		part.Kind = compose.ChangeRule
		a.Rule = changeCities(a.Rule, func(old []string) []string {
			return slices.DeleteFunc(slices.Clone(old), func(city string) bool { return slices.Contains(cities, city) })
		})
	case rewriteWords.MatchString(wish):
		part.Kind = compose.Rewrite
		part.Texts = findTexts(wish, request)
	}
	if part.Kind != compose.ChangeRule && len(part.Texts) == 0 {
		part.Kind, part.Reason = compose.Impossible, compose.NotEditable
	}
	return part
}

// changeCities changes the condition for all customers. It adds one when there
// is none, and removes one that would be empty.
func changeCities(rule segment.Rule, change func([]string) []string) segment.Rule {
	conditions, cities := []segment.Condition{}, []string{}
	for _, condition := range rule.Conditions {
		if city, ok := condition.(segment.City); ok {
			cities = city.Cities
			continue
		}
		conditions = append(conditions, condition)
	}
	if cities = change(cities); len(cities) > 0 {
		slices.Sort(cities)
		conditions = append([]segment.Condition{segment.City{Cities: slices.Compact(cities)}}, conditions...)
	}
	return segment.Rule{Conditions: conditions, AnyOf: rule.AnyOf}
}

// findTexts returns the existing texts that a wish is about.
func findTexts(wish string, request compose.EditRequest) []editTarget {
	named := func(language string) bool {
		words := languageWords[language]
		return words != nil && words.MatchString(wish)
	}
	namesOne := slices.ContainsFunc(request.Languages, named)
	targets := []editTarget{}
	for _, text := range request.Texts {
		if !namesOne || named(text.Language) {
			targets = append(targets, editTarget{text.Language, text.Variant, findFields(wish)})
		}
	}
	return targets
}

// findTargets returns the texts that a translation creates.
func findTargets(wish string, request compose.EditRequest, wanted func(string) bool) []editTarget {
	targets := []editTarget{}
	for _, language := range request.Available {
		if languageWords[language] == nil || !wanted(language) {
			continue
		}
		for _, text := range request.Texts {
			if text.Language == request.MainLanguage {
				targets = append(targets, editTarget{language, text.Variant, findFields(wish)})
			}
		}
	}
	return targets
}

func findFields(wish string) []string {
	sms, email := smsWords.MatchString(wish), emailWords.MatchString(wish)
	switch {
	case sms && !email:
		return compose.TextFields[:1]
	case email && !sms:
		return compose.TextFields[1:]
	default:
		return compose.TextFields
	}
}
