package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/content"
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
	filter, args, err := buildSegmentFilter(rule, time.Now())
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

// LongestValues returns the longest value of each variable in the audience.
// They may come from different customers, so the result is a safe upper bound.
// It expects a rule that has already been validated.
func (s *Segments) LongestValues(ctx context.Context, rule segment.Rule) (content.Recipient, error) {
	filter, args, err := buildSegmentFilter(rule, time.Now())
	if err != nil {
		return content.Recipient{}, err
	}

	query := `
		SELECT
			coalesce((array_agg(first_name ORDER BY char_length(first_name) DESC))[1], ''),
			coalesce((array_agg(last_name ORDER BY char_length(last_name) DESC))[1], ''),
			coalesce((array_agg(city ORDER BY char_length(city) DESC))[1], '')
		FROM customers c
		WHERE ` + filter

	var longest content.Recipient
	err = s.pool.QueryRow(ctx, query, args...).Scan(&longest.FirstName, &longest.LastName, &longest.City)
	if err != nil {
		return content.Recipient{}, fmt.Errorf("find longest values: %w", err)
	}
	return longest, nil
}

// SampleRecipients returns customers of the audience: first the one with the
// longest values, then the oldest ones. It expects a validated rule.
func (s *Segments) SampleRecipients(ctx context.Context, rule segment.Rule, limit int) ([]content.Recipient, error) {
	filter, args, err := buildSegmentFilter(rule, time.Now())
	if err != nil {
		return nil, err
	}
	args = append(args, limit-1)

	query := fmt.Sprintf(`
		WITH longest AS (
			SELECT id, first_name, last_name, city FROM customers c
			WHERE %[1]s
			ORDER BY char_length(first_name) + char_length(last_name) + char_length(city) DESC, id
			LIMIT 1
		), others AS (
			SELECT id, first_name, last_name, city FROM customers c
			WHERE %[1]s AND id <> (SELECT id FROM longest)
			ORDER BY id
			LIMIT $%[2]d
		)
		SELECT first_name, last_name, city FROM longest
		UNION ALL
		SELECT first_name, last_name, city FROM others`, filter, len(args))

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("find sample recipients: %w", err)
	}
	samples, err := pgx.CollectRows(rows, pgx.RowToStructByPos[content.Recipient])
	if err != nil {
		return nil, fmt.Errorf("read sample recipients: %w", err)
	}
	return samples, nil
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
