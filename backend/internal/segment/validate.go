package segment

import (
	"fmt"
	"slices"
	"strings"
)

const (
	maxConditions = 10
	maxDays       = 3650
	maxCount      = 1_000
	maxAmountTRY  = 10_000_000
)

// Vocabulary lists the values that really exist in the customer data.
type Vocabulary struct {
	Cities     []string
	Categories []string
}

// Problem describes one mistake, precisely enough for the LLM or the
// marketer to correct it.
type Problem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// ValidationError contains every problem of a rule, not only the first one.
type ValidationError struct {
	Problems []Problem
}

func (e *ValidationError) Error() string {
	lines := make([]string, len(e.Problems))
	for i, problem := range e.Problems {
		lines[i] = problem.Path + ": " + problem.Message
	}
	return "invalid segment rule: " + strings.Join(lines, "; ")
}

// Validate returns a *ValidationError when the rule must not be used.
func (r Rule) Validate(vocabulary Vocabulary) error {
	v := &validator{vocabulary: vocabulary, path: "conditions"}
	if len(r.Conditions) > maxConditions {
		v.report("", "must have at most %d items", maxConditions)
	}
	for i, condition := range r.Conditions {
		v.path = fmt.Sprintf("conditions[%d]", i)
		condition.validate(v)
	}

	if len(v.problems) > 0 {
		return &ValidationError{Problems: v.problems}
	}
	return nil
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
	problems   []Problem
}

func (v *validator) report(field, format string, args ...any) {
	v.problems = append(v.problems, Problem{
		Path:    v.path + field,
		Message: fmt.Sprintf(format, args...),
	})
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
