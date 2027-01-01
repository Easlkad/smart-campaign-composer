package content

import (
	"regexp"
	"slices"
)

// writtenLanguages are the languages that every campaign can be written in.
var writtenLanguages = []string{"tr", "en"}

var languageCode = regexp.MustCompile(`^[a-z]{2}$`)

// Text is what one variant of a campaign says in one language.
type Text struct {
	// Language is a two-letter code, such as "tr".
	Language string  `json:"language"`
	Variant  Variant `json:"variant"`
	Content
}

// IsLanguage checks the form of a code, not whether the language exists.
func IsLanguage(code string) bool { return languageCode.MatchString(code) }

// LanguagesOf lists the languages that a campaign may have texts in. The main
// language is the one of the brief, which can be any language.
func LanguagesOf(mainLanguage string) []string {
	if slices.Contains(writtenLanguages, mainLanguage) {
		return writtenLanguages
	}
	return append([]string{mainLanguage}, writtenLanguages...)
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
// main language these are also the ones who speak none of the languages.
type Readers struct {
	Language     string
	MainLanguage string
}
