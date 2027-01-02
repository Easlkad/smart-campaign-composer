package campaign

import (
	"cmp"
	"errors"
	"reflect"
	"slices"
	"strings"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

// Text is what one variant of a campaign says in one language.
type Text struct {
	// Language is a two-letter code, such as "tr".
	Language string          `json:"language"`
	Variant  content.Variant `json:"variant"`
	content.Content
	// WrittenFor is the rule that the text was written for, or that the
	// marketer has checked it against. Nil means the rule of the campaign. It
	// is only compared, never used to select customers.
	WrittenFor *segment.Rule `json:"written_for"`
	// Edited means that the marketer has changed the text by hand.
	Edited bool `json:"edited"`
	// Recheck means that text A was written again after the marketer had edited
	// this text B.
	Recheck bool `json:"recheck"`
}

// OutdatedTextsError names texts that the marketer has to check again, such as
// "tr.a". Most were written for another audience and may say what is not true
// for the customers of now.
type OutdatedTextsError struct{ Texts []string }

func (e *OutdatedTextsError) Error() string {
	return "these texts must be checked again: " + strings.Join(e.Texts, ", ")
}

// MissingTextsError says that some recipients speak a language that the
// campaign should have a text in, and nobody has accepted to do without it.
type MissingTextsError struct{ Languages []string }

func (e *MissingTextsError) Error() string {
	return "texts are missing for these languages: " + strings.Join(e.Languages, ", ")
}

// MissingVariantError says that the A/B test has no text B in some of the
// languages that recipients are written to in.
// Nobody can accept that: the test would compare languages, not texts.
type MissingVariantError struct{ Languages []string }

func (e *MissingVariantError) Error() string {
	return "text B is missing for these languages: " + strings.Join(e.Languages, ", ")
}

// checkTexts runs on every save, because the texts come from the browser.
func checkTexts(draft Draft) error {
	var problems validation.Problems
	if draft.AngleB != "" && !draft.AngleB.Known() {
		problems.AddCoded("angle_b", "angle", "", "unknown value %q", draft.AngleB)
	}
	seen := map[textKey]bool{}
	for _, text := range draft.Texts {
		key := textKey{text.Language, text.Variant}
		if seen[key] || !slices.Contains(draft.Languages, text.Language) {
			problems.AddCoded(text.Language, "language", "", "must appear once for each variant and be one of: %s", strings.Join(draft.Languages, ", "))
		}
		if text.Variant != content.A && (text.Variant != content.B || draft.AngleB == "") {
			problems.AddCoded(text.Language, "variant", "", "must be a, or b in a campaign with an angle for it")
		}
		seen[key] = true
	}
	if err := problems.Err(); err != nil {
		return errors.Join(ErrInvalidContent, err)
	}
	return nil
}

type textKey struct {
	language string
	variant  content.Variant
}

// rememberOrigins fills in what the draft does not say about its texts. An
// edit of the rule must not make an older text look as if it was made for it.
func (d *Draft) rememberOrigins(saved Draft) {
	origins := map[textKey]*segment.Rule{}
	for _, text := range saved.Texts {
		origins[textKey{text.Language, text.Variant}] = cmp.Or(text.WrittenFor, &saved.Rule)
	}
	d.Texts = slices.Clone(d.Texts) // They still belong to the caller.
	for i, text := range d.Texts {
		if text.WrittenFor == nil {
			d.Texts[i].WrittenFor = origins[textKey{text.Language, text.Variant}]
		}
	}
}

// sameAs ignores the order of the texts and of the languages.
func (d Draft) sameAs(other Draft) bool { return reflect.DeepEqual(d.ordered(), other.ordered()) }

func (d Draft) ordered() Draft {
	d.Languages = slices.Sorted(slices.Values(d.Languages))
	d.Texts = slices.Clone(d.Texts)
	for i, text := range d.Texts {
		d.Texts[i].WrittenFor = cmp.Or(text.WrittenFor, &d.Rule)
	}
	slices.SortFunc(d.Texts, func(a, b Text) int {
		return cmp.Or(cmp.Compare(a.Language, b.Language), cmp.Compare(a.Variant, b.Variant))
	})
	return d
}

func (c Campaign) findOutdatedTexts() []string {
	var outdated []string
	for _, text := range c.Texts {
		if text.Recheck || text.WrittenFor != nil && !text.WrittenFor.Equal(c.Rule) {
			outdated = append(outdated, text.Language+"."+string(text.Variant))
		}
	}
	return outdated
}

// TextLanguages lists the languages that the campaign has a text in. Text A
// decides that, because text B never stands alone.
func (c Campaign) TextLanguages() []string { return c.languagesOf(content.A) }

func (c Campaign) languagesOf(variant content.Variant) []string {
	languages := []string{}
	for _, text := range c.Texts {
		if text.Variant == variant {
			languages = append(languages, text.Language)
		}
	}
	return languages
}

// UnpairedLanguages lists the languages that have only text A in an A/B test.
func (c Campaign) UnpairedLanguages() []string {
	if c.AngleB == "" {
		return nil
	}
	written := c.languagesOf(content.B)
	return slices.DeleteFunc(c.TextLanguages(), func(language string) bool { return slices.Contains(written, language) })
}

// findMissingVariants leaves out the unpaired texts that nobody gets. The main
// text is also for everybody whose own language has none.
func (c Campaign) findMissingVariants(audience segment.Audience) []string {
	available := c.TextLanguages()
	return slices.DeleteFunc(c.UnpairedLanguages(), func(unpaired string) bool {
		return !slices.ContainsFunc(audience.Languages, func(group segment.LanguageAudience) bool {
			return group.Reachable() && content.LanguageFor(group.Language, c.Language, available) == unpaired
		})
	})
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
		needed := content.LanguageFor(group.Language, c.Language, c.Languages)
		if slices.Contains(fallbacksAccepted, needed) {
			needed = content.LanguageFor(group.Language, c.Language, available)
		}
		if !slices.Contains(available, needed) && !slices.Contains(missing, needed) {
			missing = append(missing, needed)
		}
	}
	return missing
}

// validateTexts puts the language and the variant in front of the path of every problem.
func validateTexts(texts []Text, longest content.Recipient, trusted content.Sites) error {
	all := &validation.Error{}
	for _, text := range texts {
		err := text.Validate(longest, trusted)
		if invalid, ok := errors.AsType[*validation.Error](err); ok {
			for _, problem := range invalid.Problems {
				problem.Path = text.Language + "." + string(text.Variant) + "." + problem.Path
				all.Problems = append(all.Problems, problem)
			}
		}
	}
	if len(all.Problems) > 0 {
		return all
	}
	return nil
}

func (d Draft) contents() []content.Content {
	contents := make([]content.Content, 0, len(d.Texts))
	for _, text := range d.Texts {
		contents = append(contents, text.Content)
	}
	return contents
}
