package compose

import (
	"context"
	"slices"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

// AudienceStore counts customers in the customer data.
type AudienceStore interface {
	VocabularySource
	// CountAudience leaves the languages of the texts empty.
	CountAudience(ctx context.Context, rule segment.Rule) (segment.Audience, error)
	// CountOverlaps splits all customers by which of the groups they meet.
	CountOverlaps(ctx context.Context, groups []segment.Group) ([]segment.Overlap, error)
	// CountDifference counts whom only the second and only the first rule selects.
	CountDifference(ctx context.Context, before, after segment.Rule) (joined, left segment.Reach, err error)
}

// AudienceCounter counts the customers that a rule selects.
type AudienceCounter struct {
	store   AudienceStore
	offered content.Languages
}

func NewAudienceCounter(store AudienceStore, offered content.Languages) *AudienceCounter {
	return &AudienceCounter{store: store, offered: offered}
}

// Count validates its arguments first, because they may come from the browser.
// Chosen is nil when nobody has chosen the languages yet.
func (c *AudienceCounter) Count(ctx context.Context, rule segment.Rule, mainLanguage string, chosen []string) (segment.Audience, error) {
	languages, err := ChooseLanguages(c.offered, mainLanguage, chosen)
	if err != nil {
		return segment.Audience{}, err
	}
	if err := c.validate(ctx, rule); err != nil {
		return segment.Audience{}, err
	}
	audience, err := c.store.CountAudience(ctx, rule)
	for i, group := range audience.Languages {
		audience.Languages[i].TextLanguage = content.LanguageFor(group.Language, mainLanguage, languages)
		audience.Languages[i].Available = slices.Contains(c.offered.With(mainLanguage), group.Language)
	}
	return audience, err
}

// Readings counts the customers of every way to understand the "or" of a rule.
// A rule without one has no readings.
func (c *AudienceCounter) Readings(ctx context.Context, rule segment.Rule) ([]segment.Reading, error) {
	if err := c.validate(ctx, rule); err != nil {
		return nil, err
	}
	if len(rule.AnyOf) == 0 {
		return rule.Readings(nil), nil
	}
	overlaps, err := c.store.CountOverlaps(ctx, rule.Parts())
	if err != nil {
		return nil, err
	}
	return rule.Readings(overlaps), nil
}

// Compare counts who joins and who leaves an audience when its rule changes.
func (c *AudienceCounter) Compare(ctx context.Context, before, after segment.Rule) (joined, left segment.Reach, err error) {
	return c.store.CountDifference(ctx, before, after)
}

func (c *AudienceCounter) validate(ctx context.Context, rule segment.Rule) error {
	vocabulary, err := c.store.Vocabulary(ctx)
	if err != nil {
		return err
	}
	return rule.Validate(vocabulary)
}
