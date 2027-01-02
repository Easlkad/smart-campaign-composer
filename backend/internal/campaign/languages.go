package campaign

import (
	"errors"
	"slices"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/validation"
)

// FillMissing completes what an older release has saved.
func (d *Draft) FillMissing(mainLanguage string) {
	if d.Languages == nil {
		d.Languages = content.LanguagesBeforeChoice(mainLanguage)
	}
	if d.Instructions == nil {
		d.Instructions = []compose.Instruction{}
	}
}

// chooseLanguages keeps the current ones when nothing was chosen. They also stay
// possible when they are not offered anymore.
func (s *Service) chooseLanguages(mainLanguage string, chosen, current []string) ([]string, error) {
	if chosen == nil && current != nil {
		return current, nil
	}
	languages, err := compose.ChooseLanguages(s.offered, mainLanguage, chosen)
	if err != nil {
		return nil, err
	}
	if len(s.findUnavailable(mainLanguage, languages, current)) > 0 {
		return nil, compose.ErrInvalidLanguages
	}
	return languages, nil
}

func (s *Service) findUnavailable(mainLanguage string, languages, current []string) []string {
	return slices.DeleteFunc(slices.Clone(languages), func(language string) bool {
		return language == mainLanguage || slices.Contains(s.offered, language) || slices.Contains(current, language)
	})
}

// checkOldLanguages explains which language of an old version is not offered
// anymore. The person has not chosen it now, so it is not their mistake.
func (s *Service) checkOldLanguages(mainLanguage string, old, current []string) error {
	var problems validation.Problems
	for _, language := range s.findUnavailable(mainLanguage, old, current) {
		problems.AddCoded("languages", "language", language, "%s is not offered anymore", language)
	}
	if err := problems.Err(); err != nil {
		return errors.Join(ErrInvalidContent, err)
	}
	return nil
}
