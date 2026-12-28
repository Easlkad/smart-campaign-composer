package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/segment"
)

// Segments answers questions about customer segments.
type Segments struct {
	pool *pgxpool.Pool
}

func NewSegments(pool *pgxpool.Pool) *Segments {
	return &Segments{pool: pool}
}

// CountAudience expects a rule that has already been validated.
func (s *Segments) CountAudience(ctx context.Context, rule segment.Rule) (segment.Audience, error) {
	filter, args, err := buildSegmentFilter(rule)
	if err != nil {
		return segment.Audience{}, err
	}

	query := `
		SELECT count(*), count(sms.customer_id), count(email.customer_id)
		FROM customers c
		LEFT JOIN channel_consents sms
			ON sms.customer_id = c.id AND sms.channel = 'sms' AND sms.granted
		LEFT JOIN channel_consents email
			ON email.customer_id = c.id AND email.channel = 'email' AND email.granted
		WHERE ` + filter

	var audience segment.Audience
	err = s.pool.QueryRow(ctx, query, args...).Scan(&audience.Total, &audience.SMS, &audience.Email)
	if err != nil {
		return segment.Audience{}, fmt.Errorf("count audience: %w", err)
	}
	return audience, nil
}

// Vocabulary returns the cities and product categories that exist in the data.
func (s *Segments) Vocabulary(ctx context.Context) (segment.Vocabulary, error) {
	const query = `
		SELECT
			ARRAY(SELECT DISTINCT city FROM customers ORDER BY city),
			ARRAY(SELECT DISTINCT category FROM products ORDER BY category)`

	var vocabulary segment.Vocabulary
	err := s.pool.QueryRow(ctx, query).Scan(&vocabulary.Cities, &vocabulary.Categories)
	if err != nil {
		return segment.Vocabulary{}, fmt.Errorf("load segment vocabulary: %w", err)
	}
	return vocabulary, nil
}
