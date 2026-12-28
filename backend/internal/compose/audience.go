package compose

import (
	"context"

	"smart-campaign-composer/internal/segment"
)

// AudienceStore counts customers in the customer data.
type AudienceStore interface {
	VocabularySource
	CountAudience(ctx context.Context, rule segment.Rule) (segment.Audience, error)
}

// AudienceCounter counts the customers that a rule selects.
type AudienceCounter struct {
	store AudienceStore
}

func NewAudienceCounter(store AudienceStore) *AudienceCounter {
	return &AudienceCounter{store: store}
}

// Count validates the rule first, because it may come from the browser.
func (c *AudienceCounter) Count(ctx context.Context, rule segment.Rule) (segment.Audience, error) {
	vocabulary, err := c.store.Vocabulary(ctx)
	if err != nil {
		return segment.Audience{}, err
	}
	if err := rule.Validate(vocabulary); err != nil {
		return segment.Audience{}, err
	}
	return c.store.CountAudience(ctx, rule)
}
