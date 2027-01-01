package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"smart-campaign-composer/internal/segment"
)

// expr is a rule in no particular shape: a condition, or several expressions
// joined by "and" or by "or". Every shape is turned into it, so that they can
// be compared by what they mean and not by how they are written.
type expr struct {
	condition segment.Condition
	anyOf     bool
	parts     []expr
	// lost marks an empty rule that was not meant to select everyone.
	lost bool
}

func leaf(condition segment.Condition) expr { return expr{condition: condition} }
func all(parts ...expr) expr                { return expr{parts: parts} }
func anyOf(parts ...expr) expr              { return expr{anyOf: true, parts: parts} }

// UnmarshalJSON reads {"all": [...]}, {"any": [...]} or a condition.
func (e *expr) UnmarshalJSON(data []byte) error {
	var group struct{ All, Any []expr }
	if err := json.Unmarshal(data, &group); err != nil {
		return err
	}
	switch {
	case group.All != nil:
		*e = all(group.All...)
	case group.Any != nil:
		*e = anyOf(group.Any...)
	default:
		condition, err := decodeCondition(data)
		*e = leaf(condition)
		return err
	}
	return nil
}

func decodeCondition(data []byte) (segment.Condition, error) {
	var rule segment.Rule
	if err := json.Unmarshal(fmt.Appendf(nil, `{"conditions":[%s]}`, data), &rule); err != nil {
		return nil, err
	}
	return rule.Conditions[0], nil
}

// customer holds the city, and for each thing that can be counted its number.
type customer struct {
	city   string
	counts map[string]int64
}

func (e expr) matches(c customer) bool {
	if e.condition == nil {
		for _, part := range e.parts {
			if part.matches(c) == e.anyOf {
				return e.anyOf
			}
		}
		return !e.anyOf
	}
	if city, ok := e.condition.(segment.City); ok {
		return slices.Contains(city.Cities, c.city)
	}
	name, bounds := counted(e.condition)
	count := c.counts[name]
	return (bounds.Min == nil || count >= *bounds.Min) && (bounds.Max == nil || count <= *bounds.Max)
}

// counted names what a condition counts. Orders of 30 and of 90 days are two
// different things here, although they depend on each other.
func counted(condition segment.Condition) (string, segment.Range) {
	switch c := condition.(type) {
	case segment.Carts:
		return fmt.Sprint("carts/", c.WithinDays, "/", c.Category), c.Count
	case segment.Orders:
		return fmt.Sprint("orders/", c.WithinDays, "/", c.Category), c.Count
	case segment.TotalSpent:
		return fmt.Sprint("spent/", c.WithinDays), c.AmountTRY
	case segment.Membership:
		return "membership", c.Days
	default:
		panic("unknown condition " + condition.Type())
	}
}

func (e expr) conditions() []segment.Condition {
	if e.condition != nil {
		return []segment.Condition{e.condition}
	}
	var conditions []segment.Condition
	for _, part := range e.parts {
		conditions = append(conditions, part.conditions()...)
	}
	return conditions
}

// equivalent tries every kind of customer that the two rules can tell apart.
func equivalent(a, b expr) bool {
	cities := map[string]bool{"elsewhere": true}
	values := map[string]map[int64]bool{}
	for _, condition := range append(a.conditions(), b.conditions()...) {
		if city, ok := condition.(segment.City); ok {
			for _, name := range city.Cities {
				cities[name] = true
			}
			continue
		}
		name, bounds := counted(condition)
		if values[name] == nil {
			values[name] = map[int64]bool{0: true}
		}
		// The answer of a condition changes only next to its bounds.
		if bounds.Min != nil {
			values[name][*bounds.Min] = true
			values[name][max(*bounds.Min-1, 0)] = true
		}
		if bounds.Max != nil {
			values[name][*bounds.Max] = true
			values[name][*bounds.Max+1] = true
		}
	}
	names := slices.Sorted(maps.Keys(values))
	for city := range cities {
		if !sameFor(a, b, customer{city: city, counts: map[string]int64{}}, names, values) {
			return false
		}
	}
	return true
}

func sameFor(a, b expr, c customer, names []string, values map[string]map[int64]bool) bool {
	if len(names) == 0 {
		return a.matches(c) == b.matches(c)
	}
	for value := range values[names[0]] {
		c.counts[names[0]] = value
		if !sameFor(a, b, c, names[1:], values) {
			return false
		}
	}
	return true
}

func sameCondition(a, b segment.Condition) bool {
	return cmp.Compare(describe(a), describe(b)) == 0
}

func describe(condition segment.Condition) string {
	if condition == nil {
		return ""
	}
	encoded, _ := json.Marshal(condition)
	return condition.Type() + string(encoded)
}
