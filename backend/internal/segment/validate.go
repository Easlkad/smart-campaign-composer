package segment

import (
	"fmt"
	"slices"

	"smart-campaign-composer/internal/validation"
)

const (
	maxConditions = 10
	maxDays       = 3650
	maxCount      = 1_000
	maxAmountTRY  = 10_000_000
)

// Vocabulary lists the values that really exist in the customer data.
type Vocabulary struct {
	Cities     []string `json:"cities"`
	Categories []string `json:"categories"`
}

// Validate returns a *validation.Error when the rule must not be used.
func (r Rule) Validate(vocabulary Vocabulary) error {
	v := &validator{vocabulary: vocabulary, path: "conditions"}
	if len(r.Conditions) > maxConditions {
		v.report("", "must have at most %d items", maxConditions)
	}
	for i, condition := range r.Conditions {
		v.path = fmt.Sprintf("conditions[%d]", i)
		condition.validate(v)
	}
	return v.problems.Err()
}

func (c City) validate(v *validator) {
	if len(c.Cities) == 0 {
		v.report(".cities", "must not be empty")
	}
	for i, city := range c.Cities {
		v.checkKnown(fmt.Sprintf(".cities[%d]", i), city, v.vocabulary.Cities)
	}
}

func (c Carts) validate(v *validator) {
	v.checkActivity(c.Count, c.WithinDays, c.Category)
}

func (o Orders) validate(v *validator) {
	v.checkActivity(o.Count, o.WithinDays, o.Category)
}

func (s TotalSpent) validate(v *validator) {
	v.checkRange(".amount_try", s.AmountTRY, maxAmountTRY)
	v.checkWithinDays(s.WithinDays)
}

func (m Membership) validate(v *validator) {
	v.checkRange(".days", m.Days, maxDays)
}

// validator collects problems found under the current path.
type validator struct {
	vocabulary Vocabulary
	path       string
	problems   validation.Problems
}

func (v *validator) report(field, format string, args ...any) {
	v.problems.Add(v.path+field, format, args...)
}

func (v *validator) checkActivity(count Range, withinDays int, category string) {
	v.checkRange(".count", count, maxCount)
	v.checkWithinDays(withinDays)
	if category != "" {
		v.checkKnown(".category", category, v.vocabulary.Categories)
	}
}

func (v *validator) checkWithinDays(days int) {
	if days < 1 || days > maxDays {
		v.report(".within_days", "must be between 1 and %d", maxDays)
	}
}

func (v *validator) checkRange(field string, r Range, limit int64) {
	if r.Min == nil && r.Max == nil {
		v.report(field, "must have min, max or both")
		return
	}
	for _, bound := range []*int64{r.Min, r.Max} {
		if bound != nil && (*bound < 0 || *bound > limit) {
			v.report(field, "must be between 0 and %d", limit)
			return
		}
	}
	if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
		v.report(field, "min must not be greater than max")
	}
}

func (v *validator) checkKnown(field, value string, known []string) {
	if !slices.Contains(known, value) {
		v.report(field, "unknown value %q", value)
	}
}
