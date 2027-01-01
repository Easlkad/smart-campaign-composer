package eval

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/turkish"
)

//go:embed content_cases.json
var contentCases []byte

// ContentCase is a brief together with facts that can be checked by code.
// Whether a text is attractive is left to people.
type ContentCase struct {
	Name string `json:"name"`
	// Language is the one to write in. The brief may be in another one.
	Language string `json:"language"`
	Brief    string `json:"brief"`
	// Rule is the audience on the screen. The marketer may have edited it, so
	// it can differ from the brief. Without a rule everybody is selected.
	Rule segment.Rule `json:"rule"`
	// Angle asks for text B of an A/B test, next to Original.
	Angle    content.Angle   `json:"angle"`
	Original content.Content `json:"original"`
	// Require must appear in the SMS and also in the email.
	Require []string `json:"require"`
	// Forbid must appear nowhere.
	Forbid []string `json:"forbid"`
}

var (
	number = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
	link   = regexp.MustCompile(`(?i)https?:|www\.|\.com\b`)
	// Turkish suffixes follow the vowels of the word: İstanbul'da, İzmir'de.
	suffixedVariable = regexp.MustCompile(`\}\}['’]?\p{L}+`)
)

func (c ContentCase) task() compose.Task {
	task := compose.Task{Brief: c.Brief, Rule: c.Rule, Readers: content.Readers{Language: c.Language, MainLanguage: c.Language}}
	if c.Angle != "" {
		task.Alternative = &compose.Alternative{Angle: c.Angle, Original: c.Original}
	}
	return task
}

// judge returns everything that is wrong with the text.
func (c ContentCase) judge(draft compose.ContentDraft, err error) []string {
	if err != nil {
		return []string{"no answer: " + err.Error()}
	}
	var faults []string
	for _, problem := range slices.Concat(draft.Problems, draft.Warnings) {
		faults = append(faults, problem.Path+" "+problem.Message)
	}

	sms, email := draft.Content.SMS, draft.Content.EmailSubject+"\n"+draft.Content.EmailBody
	for _, fact := range c.Require {
		if !turkish.ContainsFold(sms, fact) {
			faults = append(faults, fmt.Sprintf("sms misses %q", fact))
		}
		if !turkish.ContainsFold(email, fact) {
			faults = append(faults, fmt.Sprintf("email misses %q", fact))
		}
	}

	all := sms + "\n" + email
	for _, phrase := range c.Forbid {
		if turkish.ContainsFold(all, phrase) {
			faults = append(faults, fmt.Sprintf("mentions %q", phrase))
		}
	}
	for _, value := range number.FindAllString(all, -1) {
		if !slices.Contains(number.FindAllString(c.Brief, -1), value) {
			faults = append(faults, "invented number "+value)
		}
	}
	if link.MatchString(all) && !link.MatchString(c.Brief) {
		faults = append(faults, "invented link")
	}
	if c.Language == "tr" {
		for _, suffix := range suffixedVariable.FindAllString(all, -1) {
			faults = append(faults, "suffix on a variable "+suffix)
		}
	}
	if c.Angle != "" {
		faults = append(faults, c.checkDifference(draft.Content)...)
	}
	return append(faults, c.checkLanguage(draft.Content)...)
}

// maxSharedWords still lets both texts state the same facts.
const maxSharedWords = 0.5

// checkDifference finds texts that only repeat the original. Whether a text
// really has its angle is left to people.
func (c ContentCase) checkDifference(written content.Content) []string {
	var faults []string
	originals := c.Original.Fields()
	for i, field := range written.Fields() {
		if shared := shareOfCommonWords(originals[i].Text, field.Text); shared > maxSharedWords {
			faults = append(faults, fmt.Sprintf("%s shares %.0f%% of its words with the original", field.Name, shared*100))
		}
	}
	return faults
}

// shareOfCommonWords divides the words that both texts have by all their words.
func shareOfCommonWords(a, b string) float64 {
	inA, all, common := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, word := range splitWords(a) {
		inA[word], all[word] = true, true
	}
	for _, word := range splitWords(b) {
		all[word] = true
		if inA[word] {
			common[word] = true
		}
	}
	return float64(len(common)) / float64(max(len(all), 1))
}

func splitWords(text string) []string {
	return strings.FieldsFunc(strings.ToLowerSpecial(unicode.TurkishCase, text), func(r rune) bool { return !unicode.IsLetter(r) })
}

// checkLanguage looks at the channels separately: one of them alone can be
// in the wrong language.
func (c ContentCase) checkLanguage(written content.Content) []string {
	var faults []string
	for name, text := range map[string]string{
		"sms": written.SMS, "email": written.EmailSubject + "\n" + written.EmailBody,
	} {
		if found := detectLanguage(text); found != c.Language {
			faults = append(faults, fmt.Sprintf("%s is in %q, want %q", name, found, c.Language))
		}
	}
	slices.Sort(faults)
	return faults
}

// commonWords are frequent in one of the languages and rare in the others.
// Spanish "de" and "en" are left out, because Turkish uses them too.
var commonWords = map[string][]string{
	"tr": {"ve", "bir", "için", "seni", "sizi", "senin", "sizin", "yeni", "bu", "ile", "indirim", "hemen", "şimdi", "kargo", "sezon"},
	"en": {"the", "and", "your", "you", "our", "is", "are", "for", "new", "with", "now", "to", "it"},
	"de": {"der", "die", "das", "und", "dein", "deinen", "deinem", "ihr", "ihren", "ihrem", "auf", "noch", "sie", "mit", "jetzt", "warenkorb", "rabatt"},
	"es": {"el", "la", "las", "los", "un", "para", "con", "tu", "rebajas", "verano"},
}

// detectLanguage counts common words. That is crude, but enough to tell
// these four languages apart. A tie means that it does not know.
func detectLanguage(text string) string {
	words := splitWords(text)
	best, bestCount := "unknown", 0
	for language, common := range commonWords {
		count := 0
		for _, word := range words {
			if slices.Contains(common, word) {
				count++
			}
		}
		if count == bestCount {
			best = "unknown"
		}
		if count > bestCount {
			best, bestCount = language, count
		}
	}
	return best
}
