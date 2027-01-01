package segment

import "smart-campaign-composer/internal/turkish"

// WithKnownSpelling replaces values that differ from the vocabulary only in
// letter case. The LLM does not always keep the case of the listed values.
// Values that are really unknown stay as they are, for Validate to reject.
func (r Rule) WithKnownSpelling(vocabulary Vocabulary) Rule {
	corrected := Rule{Conditions: spellAll(r.Conditions, vocabulary)}
	for _, group := range r.AnyOf {
		corrected.AnyOf = append(corrected.AnyOf, Group{Conditions: spellAll(group.Conditions, vocabulary)})
	}
	return corrected
}

func spellAll(conditions []Condition, vocabulary Vocabulary) []Condition {
	corrected := make([]Condition, len(conditions))
	for i, condition := range conditions {
		corrected[i] = withKnownSpelling(condition, vocabulary)
	}
	return corrected
}

func withKnownSpelling(condition Condition, vocabulary Vocabulary) Condition {
	switch c := condition.(type) {
	case City:
		cities := make([]string, len(c.Cities))
		for i, city := range c.Cities {
			cities[i] = knownSpelling(city, vocabulary.Cities)
		}
		c.Cities = cities
		return c
	case Carts:
		c.Category = knownSpelling(c.Category, vocabulary.Categories)
		return c
	case Orders:
		c.Category = knownSpelling(c.Category, vocabulary.Categories)
		return c
	default:
		return condition
	}
}

func knownSpelling(value string, known []string) string {
	for _, candidate := range known {
		if turkish.EqualFold(candidate, value) {
			return candidate
		}
	}
	return value
}
