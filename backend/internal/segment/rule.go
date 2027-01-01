// Package segment defines which customers a campaign targets.
//
// Rules are written by an LLM, so nothing in a Rule may be trusted before
// Validate has accepted it.
package segment

import (
	"slices"
	"strings"
)

// Rule selects the customers who meet every condition and, if there are
// groups, also at least one of the groups.
// A rule without conditions and groups selects all customers.
type Rule struct {
	Conditions []Condition
	AnyOf      []Group
}

// Group is one side of an "or". A customer must meet all of its conditions.
type Group struct {
	Conditions []Condition
}

// SelectsEveryone reports whether the rule leaves nobody out.
func (r Rule) SelectsEveryone() bool { return len(r.Conditions) == 0 && len(r.AnyOf) == 0 }

// Numbered lists every condition in the order that Gap.ReplacedBy counts in:
// first those for all customers, then those of each group.
func (r Rule) Numbered() []Condition {
	conditions := slices.Clone(r.Conditions)
	for _, group := range r.AnyOf {
		conditions = append(conditions, group.Conditions...)
	}
	return conditions
}

// Equal reports whether both rules say the same. Neither the order matters nor
// whether a condition stands beside the groups or is repeated in each of them.
func (r Rule) Equal(other Rule) bool { return slices.Equal(r.canonical(), other.canonical()) }

// canonical writes out every way to belong to the audience.
func (r Rule) canonical() []string {
	if len(r.AnyOf) == 0 {
		return []string{canonical(r.Conditions)}
	}
	var ways []string
	for _, group := range r.AnyOf {
		ways = append(ways, canonical(slices.Concat(r.Conditions, group.Conditions)))
	}
	slices.Sort(ways)
	return slices.Compact(ways)
}

func canonical(all []Condition) string {
	conditions := make([]string, 0, len(all))
	for _, condition := range all {
		if city, ok := condition.(City); ok {
			condition = City{Cities: slices.Sorted(slices.Values(city.Cities))}
		}
		// Conditions hold only numbers and text, so encoding cannot fail.
		encoded, _ := encodeCondition(condition)
		conditions = append(conditions, string(encoded))
	}
	slices.Sort(conditions)
	return strings.Join(slices.Compact(conditions), "\n")
}

// Condition is one testable statement about a customer.
type Condition interface {
	// Type is the name of the condition in JSON.
	Type() string
	validate(v *validator)
}

// City matches customers who live in any of the cities.
type City struct {
	Cities []string `json:"cities"`
}

// Carts matches customers by how many carts they added products to recently.
// "Did not add anything to a cart" is a count with a maximum of zero.
type Carts struct {
	Count      Range  `json:"count"`
	WithinDays int    `json:"within_days"`
	Category   string `json:"category,omitempty"`
}

// Orders matches customers by how many orders they placed recently.
// "Did not buy anything" is a count with a maximum of zero.
type Orders struct {
	Count      Range  `json:"count"`
	WithinDays int    `json:"within_days"`
	Category   string `json:"category,omitempty"`
}

// TotalSpent matches customers by the sum of their recent orders.
type TotalSpent struct {
	AmountTRY  Range `json:"amount_try"`
	WithinDays int   `json:"within_days"`
}

// Membership matches customers by the number of days since they signed up.
type Membership struct {
	Days Range `json:"days"`
}

func (City) Type() string       { return "city" }
func (Carts) Type() string      { return "carts" }
func (Orders) Type() string     { return "orders" }
func (TotalSpent) Type() string { return "total_spent" }
func (Membership) Type() string { return "membership" }

// Range includes both of its bounds. A missing bound means no limit.
type Range struct {
	Min *int64 `json:"min,omitempty"`
	Max *int64 `json:"max,omitempty"`
}

func AtLeast(minimum int64) Range { return Range{Min: &minimum} }
func AtMost(maximum int64) Range  { return Range{Max: &maximum} }
