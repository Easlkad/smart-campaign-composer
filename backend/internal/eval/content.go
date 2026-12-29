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
	return append(faults, c.checkLanguage(draft.Content)...)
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
var commonWords = map[string][]string{
	"tr": {"ve", "bir", "için", "seni", "sizi", "senin", "sizin", "yeni", "bu", "ile", "indirim", "hemen", "şimdi", "kargo", "sezon"},
	"en": {"the", "and", "your", "you", "our", "is", "are", "for", "new", "with", "now", "to", "it"},
	"de": {"der", "die", "das", "und", "dein", "deinen", "deinem", "ihr", "ihren", "ihrem", "auf", "noch", "sie", "mit", "jetzt", "warenkorb", "rabatt"},
	"es": {"el", "la", "las", "los", "de", "en", "un", "para", "con", "tu", "rebajas", "verano"},
}

// detectLanguage counts common words. That is crude, but enough to tell
// these four languages apart. A tie means that it does not know.
func detectLanguage(text string) string {
	words := strings.FieldsFunc(strings.ToLowerSpecial(unicode.TurkishCase, text), func(r rune) bool { return !unicode.IsLetter(r) })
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
