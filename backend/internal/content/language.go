package content

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// maxLanguages keeps the number of texts for one campaign, and of calls to the
// model, within what a person can read.
const maxLanguages = 10

var languageCode = regexp.MustCompile(`^[a-z]{2}$`)

// IsLanguage checks the form of a code, not whether the language exists.
func IsLanguage(code string) bool { return languageCode.MatchString(code) }

// Languages are the ones that this installation offers for messages.
type Languages []string

// ParseLanguages reads a list such as "tr,en". No other place knows which
// languages there are, so a new one needs no change of the code.
func ParseLanguages(list string) (Languages, error) {
	var languages Languages
	for _, code := range strings.Split(list, ",") {
		code = strings.ToLower(strings.TrimSpace(code))
		if !IsLanguage(code) || slices.Contains(languages, code) {
			return nil, fmt.Errorf("%q must be a two-letter code that is listed once, such as tr", code)
		}
		languages = append(languages, code)
	}
	if len(languages) > maxLanguages {
		return nil, fmt.Errorf("at most %d languages are possible, got %d", maxLanguages, len(languages))
	}
	return languages, nil
}

// With returns all of them for a campaign, its main language first. That is the
// one of the brief, which can be any language.
func (l Languages) With(mainLanguage string) []string {
	all := []string{mainLanguage}
	for _, language := range l {
		if language != mainLanguage {
			all = append(all, language)
		}
	}
	return all
}

// LanguagesBeforeChoice are those of a campaign from before marketers could
// choose the languages. They never change.
func LanguagesBeforeChoice(mainLanguage string) []string {
	return Languages{"tr", "en"}.With(mainLanguage)
}

// LanguageFor picks the text for a customer: their own language if there is a
// text in it, otherwise the main one. An unknown language is empty.
func LanguageFor(spoken, mainLanguage string, available []string) string {
	if slices.Contains(available, spoken) {
		return spoken
	}
	return mainLanguage
}

// Readers are the customers whom a text in Language is written for. In the
// main language these are also the ones who speak none of Languages.
type Readers struct {
	Language     string
	MainLanguage string
	// Languages are all that the campaign is written in.
	Languages []string
}
