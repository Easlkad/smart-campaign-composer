package compose

import (
	"context"
	"errors"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

var ErrInvalidLanguage = errors.New("a language must be a two-letter code, such as tr")

// AudienceStore counts customers in the customer data.
type AudienceStore interface {
	VocabularySource
	// CountAudience leaves the languages of the texts empty.
	CountAudience(ctx context.Context, rule segment.Rule) (segment.Audience, error)
}

// AudienceCounter counts the customers that a rule selects.
type AudienceCounter struct {
	store AudienceStore
}

func NewAudienceCounter(store AudienceStore) *AudienceCounter {
	return &AudienceCounter{store: store}
}

// Count validates its arguments first, because they may come from the browser.
func (c *AudienceCounter) Count(ctx context.Context, rule segment.Rule, mainLanguage string) (segment.Audience, error) {
	if !content.IsLanguage(mainLanguage) {
		return segment.Audience{}, ErrInvalidLanguage
	}
	vocabulary, err := c.store.Vocabulary(ctx)
	if err != nil {
		return segment.Audience{}, err
	}
	if err := rule.Validate(vocabulary); err != nil {
		return segment.Audience{}, err
	}
	audience, err := c.store.CountAudience(ctx, rule)
	for i, group := range audience.Languages {
		audience.Languages[i].TextLanguage = content.LanguageFor(group.Language, mainLanguage, content.LanguagesOf(mainLanguage))
	}
	return audience, err
}
