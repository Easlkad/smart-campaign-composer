package compose

import (
	"errors"
	"slices"

	"smart-campaign-composer/internal/content"
)

var (
	ErrInvalidLanguage  = errors.New("a language must be a two-letter code, such as tr")
	ErrInvalidLanguages = errors.New("the languages must be different ones that are offered here, and the one of the brief must be among them")
)

// ChooseLanguages returns the languages of a campaign, the main one first.
// Without a choice these are all that are offered. It does not check that the
// chosen ones are offered: an older campaign may have others.
func ChooseLanguages(offered content.Languages, mainLanguage string, chosen []string) ([]string, error) {
	if !content.IsLanguage(mainLanguage) {
		return nil, ErrInvalidLanguage
	}
	if chosen == nil {
		return offered.With(mainLanguage), nil
	}
	for i, language := range chosen {
		if !content.IsLanguage(language) || slices.Contains(chosen[:i], language) {
			return nil, ErrInvalidLanguages
		}
	}
	if !slices.Contains(chosen, mainLanguage) {
		return nil, ErrInvalidLanguages
	}
	return content.Languages(chosen).With(mainLanguage), nil
}
