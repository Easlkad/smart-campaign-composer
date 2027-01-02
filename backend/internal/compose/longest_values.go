package compose

import (
	"context"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

// everybody is the rule without conditions.
var everybody = segment.Rule{}

// LongestValuesSource returns the longest value of each variable in the
// audience of a rule.
type LongestValuesSource interface {
	LongestValues(ctx context.Context, rule segment.Rule) (content.Recipient, error)
}

// LongestValuesFor returns the values that the texts are checked with. The
// longest ones of all customers are found at once, and a text that fits with
// them fits for every audience. Only when one does not fit, the audience itself
// is searched, so nobody has to shorten a text for a customer outside of it.
func LongestValuesFor(
	ctx context.Context, source LongestValuesSource, rule segment.Rule, texts ...content.Content,
) (content.Recipient, error) {
	longest, err := source.LongestValues(ctx, everybody)
	if err != nil {
		return content.Recipient{}, err
	}
	for _, text := range texts {
		if text.IsTooLongWith(longest) {
			return source.LongestValues(ctx, rule)
		}
	}
	return longest, nil
}
