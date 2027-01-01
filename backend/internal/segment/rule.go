// Package segment defines which customers a campaign targets.
//
// Rules are written by an LLM, so nothing in a Rule may be trusted before
// Validate has accepted it.
package segment

import "slices"

// Rule selects the customers who meet every condition.
// A rule without conditions selects all customers.
type Rule struct {
	Conditions []Condition
}

// SelectsEveryone reports whether the rule leaves nobody out.
func (r Rule) SelectsEveryone() bool { return len(r.Conditions) == 0 }

// Equal reports whether both rules say the same. The order does not matter,
// because a customer has to meet every condition.
func (r Rule) Equal(other Rule) bool { return slices.Equal(r.canonical(), other.canonical()) }

func (r Rule) canonical() []string {
	conditions := make([]string, 0, len(r.Conditions))
	for _, condition := range r.Conditions {
		if city, ok := condition.(City); ok {
			condition = City{Cities: slices.Sorted(slices.Values(city.Cities))}
		}
		// Conditions hold only numbers and text, so encoding cannot fail.
		encoded, _ := encodeCondition(condition)
		conditions = append(conditions, string(encoded))
	}
	slices.Sort(conditions)
	return conditions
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
