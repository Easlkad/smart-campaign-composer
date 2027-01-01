package segment

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"smart-campaign-composer/internal/validation"
)

// Gap is a part of the brief that the rule cannot express.
type Gap struct {
	// Quote repeats the part in the words of the brief.
	Quote  string    `json:"quote"`
	Reason GapReason `json:"reason"`
	// ReplacedBy is the index, in Rule.Numbered, of the condition that stands in
	// for the part without its detail: "bought anything" for "bought a book".
	// It is nil when the part was left out.
	ReplacedBy *int `json:"replaced_by"`
	// Effect is derived by ResolveGaps. From outside it accepts only Unchecked,
	// which claims nothing.
	Effect GapEffect `json:"effect"`
}

type GapReason string

const (
	// UnknownValue is a city or category that does not exist in the data.
	UnknownValue GapReason = "unknown_value"
	// NotSelectable is a property that no condition covers, such as age.
	NotSelectable GapReason = "not_selectable"
	// Alternative is an "or" between different conditions. Only campaigns from
	// before rules had groups still contain it.
	Alternative GapReason = "alternative"
	// Instruction is text that does not describe customers at all.
	Instruction GapReason = "instruction"
	// MessageLanguage is a wish for the language of the messages. Customers
	// get their own language instead, whatever the rule says.
	MessageLanguage GapReason = "message_language"
)

// GapReasons lists every reason.
var GapReasons = []GapReason{UnknownValue, NotSelectable, Alternative, Instruction, MessageLanguage}

// orWords are the words for "or" in the languages that briefs are likely to be
// written in, with the common misspelling "yada". Finding one too many only
// makes an explanation more careful.
var orWords = regexp.MustCompile(`(?i)\b(veya|veyahut|yahut|ya\s*da|or|oder|ou|o)\b`)

// GapEffect compares the selected customers to those that the brief means.
type GapEffect string

const (
	Wider    GapEffect = "wider"
	Narrower GapEffect = "narrower"
	Unclear  GapEffect = "unclear"
	NoEffect GapEffect = "none"
	// Unchecked means that the marketer has edited the rule since. Only they
	// know whether it covers the part now.
	Unchecked GapEffect = "unchecked"
)

// SelectsEveryoneByAccident tells a rule without conditions that was meant from
// one that remains when the audience of the brief was not understood.
func SelectsEveryoneByAccident(rule Rule, gaps []Gap) bool {
	return rule.SelectsEveryone() && slices.ContainsFunc(gaps, func(gap Gap) bool { return gap.Reason != MessageLanguage })
}

// UncheckGaps keeps the gaps of a rule that the marketer has edited, without
// the explanations that described the rule before.
func UncheckGaps(gaps []Gap) []Gap {
	unchecked := make([]Gap, len(gaps))
	for i, gap := range gaps {
		unchecked[i] = Gap{Quote: gap.Quote, Reason: gap.Reason, Effect: Unchecked}
		if gap.Reason == MessageLanguage {
			unchecked[i].Effect = NoEffect // No rule can cover it.
		}
	}
	return unchecked
}

// ResolveGaps checks the gaps of a rule and fills in their effects. The brief
// is the one that the gaps are quoted from.
func ResolveGaps(gaps []Gap, rule Rule, brief string) ([]Gap, error) {
	var problems validation.Problems
	conditions := rule.Numbered()
	hasOr := orWords.MatchString(brief)
	resolved := make([]Gap, len(gaps))
	for i, gap := range gaps {
		path := fmt.Sprintf("unsupported[%d]", i)
		if strings.TrimSpace(gap.Quote) == "" {
			problems.Add(path+".quote", "must not be empty")
		}
		if !slices.Contains(GapReasons, gap.Reason) {
			problems.Add(path+".reason", "unknown value %q", gap.Reason)
		}
		if gap.ReplacedBy != nil && (*gap.ReplacedBy < 0 || *gap.ReplacedBy >= len(conditions)) {
			problems.Add(path+".replaced_by", "must be the index of a condition or null")
			continue
		}
		if gap.Reason == MessageLanguage {
			gap.ReplacedBy = nil
		}
		gap.Effect = gap.effectOn(conditions, hasOr)
		resolved[i] = gap
	}
	return resolved, problems.Err()
}

func (g Gap) effectOn(conditions []Condition, hasOr bool) GapEffect {
	if g.Reason == MessageLanguage {
		return NoEffect
	}
	if g.Effect == Unchecked {
		return Unchecked
	}
	if g.Reason == Instruction {
		return NoEffect
	}
	if g.ReplacedBy == nil && (hasOr || g.Reason == Alternative) {
		// Without B, "A or B" selects fewer customers and "A and B" more. The
		// gap does not say which of them the part belonged to.
		return Unclear
	}
	if g.ReplacedBy == nil {
		// Customers must meet every condition, so one less lets more of them in.
		return Wider
	}
	// A condition that lets more customers in does so for the whole rule, in a
	// group as well as beside them.
	switch condition := conditions[*g.ReplacedBy].(type) {
	case City:
		return Wider
	case Carts:
		return condition.Count.effectOfMissingDetail()
	case Orders:
		return condition.Count.effectOfMissingDetail()
	case TotalSpent:
		return condition.AmountTRY.effectOfMissingDetail()
	default:
		return Unclear
	}
}

// effectOfMissingDetail follows from what is counted. Without its detail a
// condition counts more: every order instead of the orders of books. More
// customers reach a minimum then, and fewer stay below a maximum.
func (r Range) effectOfMissingDetail() GapEffect {
	switch {
	case r.Min != nil && r.Max == nil:
		return Wider
	case r.Min == nil && r.Max != nil:
		return Narrower
	default:
		return Unclear
	}
}
