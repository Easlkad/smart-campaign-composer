package segment

import "slices"

// Reading is one way to understand a rule with an "or".
type Reading struct {
	Rule Rule `json:"rule"`
	// Total counts the customers whom the rule selects.
	Total int `json:"total"`
	// Groups counts them for each group. A customer may be in several.
	Groups []int `json:"groups"`
}

// Overlap counts the customers who meet the same ones of several groups.
type Overlap struct {
	Meets     []bool
	Customers int
}

// Parts returns the conditions for all customers as the first group, followed
// by the groups of the "or".
func (r Rule) Parts() []Group {
	return slices.Concat([]Group{{Conditions: r.Conditions}}, r.AnyOf)
}

// Readings returns the ways to understand a rule, beginning with the rule
// itself. "A, B or C" can mean "A, and also B or C", "A and B, or C" and "any of
// the three". A model cannot tell when a brief leaves that open.
//
// Each one selects everybody whom the one before it selects, and maybe more.
// The overlaps are those of the parts of the rule.
func (r Rule) Readings(overlaps []Overlap) []Reading {
	if len(r.AnyOf) == 0 {
		return []Reading{}
	}
	asWritten := Reading{Rule: r, Groups: make([]int, len(r.AnyOf))}
	withFirst := Reading{Rule: r.joinFirstGroup(), Groups: make([]int, len(r.AnyOf))}
	anyPart := Reading{Rule: Rule{Conditions: []Condition{}, AnyOf: r.Parts()}, Groups: make([]int, len(r.AnyOf)+1)}
	for _, overlap := range overlaps {
		shared, groups := overlap.Meets[0], overlap.Meets[1:]
		if shared {
			asWritten.add(groups, overlap.Customers)
		}
		withFirst.add(slices.Concat([]bool{shared && groups[0]}, groups[1:]), overlap.Customers)
		anyPart.add(overlap.Meets, overlap.Customers)
	}
	if len(r.Conditions) == 0 {
		return []Reading{asWritten}
	}
	if len(r.AnyOf) == 1 {
		return []Reading{asWritten, anyPart} // With one group, withFirst is the same as the rule.
	}
	return []Reading{asWritten, withFirst, anyPart}
}

// joinFirstGroup moves the conditions for all customers into the first group.
func (r Rule) joinFirstGroup() Rule {
	first := Group{Conditions: slices.Concat(r.Conditions, r.AnyOf[0].Conditions)}
	return Rule{Conditions: []Condition{}, AnyOf: slices.Concat([]Group{first}, r.AnyOf[1:])}
}

func (r *Reading) add(meets []bool, customers int) {
	if slices.Contains(meets, true) {
		r.Total += customers
	}
	for i, met := range meets {
		if met {
			r.Groups[i] += customers
		}
	}
}
