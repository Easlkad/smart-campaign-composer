package campaign

import (
	"errors"
	"slices"
	"strings"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

// MissingTextsError says that some recipients speak a language that the
// campaign should have a text in, and nobody has accepted to do without it.
type MissingTextsError struct{ Languages []string }

func (e *MissingTextsError) Error() string {
	return "texts are missing for these languages: " + strings.Join(e.Languages, ", ")
}

// checkLanguages runs on every save, because the texts come from the browser.
func checkLanguages(mainLanguage string, texts []content.Text) error {
	if !content.IsLanguage(mainLanguage) {
		return compose.ErrInvalidLanguage
	}
	var problems validation.Problems
	allowed := content.LanguagesOf(mainLanguage)
	seen := map[string]bool{}
	for _, text := range texts {
		if seen[text.Language] || !slices.Contains(allowed, text.Language) {
			problems.AddCoded(text.Language, "language", "", "must appear once and be one of: %s", strings.Join(allowed, ", "))
		}
		seen[text.Language] = true
	}
	if err := problems.Err(); err != nil {
		return errors.Join(ErrInvalidContent, err)
	}
	return nil
}

// TextLanguages lists the languages that the campaign has a text in.
func (c Campaign) TextLanguages() []string {
	languages := make([]string, len(c.Texts))
	for i, text := range c.Texts {
		languages[i] = text.Language
	}
	return languages
}

// findMissingTexts lists the languages that a recipient needs. The main one
// cannot be replaced, so accepting its absence changes nothing.
func (c Campaign) findMissingTexts(audience segment.Audience, fallbacksAccepted []string) []string {
	available := c.TextLanguages()
	var missing []string
	for _, group := range audience.Languages {
		if !group.Reachable() {
			continue
		}
		needed := content.LanguageFor(group.Language, c.Language, content.LanguagesOf(c.Language))
		if slices.Contains(fallbacksAccepted, needed) {
			needed = content.LanguageFor(group.Language, c.Language, available)
		}
		if !slices.Contains(available, needed) && !slices.Contains(missing, needed) {
			missing = append(missing, needed)
		}
	}
	return missing
}

// validateTexts puts the language in front of the path of every problem.
func validateTexts(texts []content.Text, longest content.Recipient) error {
	all := &validation.Error{}
	for _, text := range texts {
		err := text.Validate(longest)
		if invalid, ok := errors.AsType[*validation.Error](err); ok {
			for _, problem := range invalid.Problems {
				problem.Path = text.Language + "." + problem.Path
				all.Problems = append(all.Problems, problem)
			}
		}
	}
	if len(all.Problems) > 0 {
		return all
	}
	return nil
}
