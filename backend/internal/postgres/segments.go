package postgres

import (
	"context"
	"fmt"
	"strings"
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
		SELECT coalesce(c.language, '') AS spoken, count(*) AS total, count(sms.customer_id), count(email.customer_id)
		FROM customers c
		LEFT JOIN channel_consents sms
			ON sms.customer_id = c.id AND sms.channel = 'sms' AND sms.granted
		LEFT JOIN channel_consents email
			ON email.customer_id = c.id AND email.channel = 'email' AND email.granted
		WHERE ` + filter + `
		GROUP BY spoken ORDER BY total DESC, spoken`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return segment.Audience{}, fmt.Errorf("count audience: %w", err)
	}
	audience := segment.Audience{Languages: []segment.LanguageAudience{}}
	var group segment.LanguageAudience
	_, err = pgx.ForEachRow(rows, []any{&group.Language, &group.Total, &group.SMS, &group.Email}, func() error {
		audience.Total += group.Total
		audience.SMS += group.SMS
		audience.Email += group.Email
		audience.Languages = append(audience.Languages, group)
		return nil
	})
	if err != nil {
		return segment.Audience{}, fmt.Errorf("count audience: %w", err)
	}
	return audience, nil
}

// ListCustomers returns the IDs of the audience. It reads all of them at once,
// so it is for small databases such as that of the eval.
func (s *Segments) ListCustomers(ctx context.Context, rule segment.Rule) ([]string, error) {
	filter, args, err := buildSegmentFilter(rule, time.Now())
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, "SELECT c.id::text FROM customers c WHERE "+filter+" ORDER BY c.id", args...)
	if err != nil {
		return nil, fmt.Errorf("list customers: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list customers: %w", err)
	}
	return ids, nil
}

// CountOverlaps splits all customers by which of the groups they meet, so that
// every condition is checked only once. It expects validated conditions.
func (s *Segments) CountOverlaps(ctx context.Context, groups []segment.Group) ([]segment.Overlap, error) {
	meets, args, err := buildGroupFilters(groups, time.Now())
	if err != nil {
		return nil, err
	}
	query := "SELECT ARRAY[" + strings.Join(meets, ", ") + "] AS meets, count(*) FROM customers c WHERE " + notDeleted + " GROUP BY meets"

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("count overlaps: %w", err)
	}
	overlaps, err := pgx.CollectRows(rows, pgx.RowToStructByPos[segment.Overlap])
	if err != nil {
		return nil, fmt.Errorf("count overlaps: %w", err)
	}
	return overlaps, nil
}

// CountDifference reads the customers once. It expects validated rules.
func (s *Segments) CountDifference(ctx context.Context, before, after segment.Rule) (joined, left segment.Reach, err error) {
	filter := &segmentFilter{asOf: time.Now()}
	old, err := filter.rule(before)
	if err != nil {
		return joined, left, err
	}
	changed, err := filter.rule(after)
	if err != nil {
		return joined, left, err
	}
	query := `
		SELECT joins, count(*), count(*) FILTER (WHERE ` + consented("sms") + `), count(*) FILTER (WHERE ` + consented("email") + `)
		FROM (SELECT c.id, (` + changed + `) AS joins, (` + old + `) AS was FROM customers c) c
		WHERE joins <> was GROUP BY joins`
	rows, err := s.pool.Query(ctx, query, filter.args...)
	if err != nil {
		return joined, left, fmt.Errorf("compare audiences: %w", err)
	}
	var joins bool
	var count segment.Reach
	_, err = pgx.ForEachRow(rows, []any{&joins, &count.Total, &count.SMS, &count.Email}, func() error {
		if joins {
			joined = count
		} else {
			left = count
		}
		return nil
	})
	if err != nil {
		return joined, left, fmt.Errorf("compare audiences: %w", err)
	}
	return joined, left, nil
}

func consented(channel string) string {
	return "EXISTS (SELECT FROM channel_consents WHERE customer_id = c.id AND granted AND channel = '" + channel + "')"
}

// LongestValues returns the longest value of each variable in the audience.
// They may come from different customers, so the result is a safe upper bound.
// It expects a rule that has already been validated.
func (s *Segments) LongestValues(ctx context.Context, rule segment.Rule) (content.Recipient, error) {
	filter, args, err := buildSegmentFilter(rule, time.Now())
	if err != nil {
		return content.Recipient{}, err
	}

	query := withCities + `
		SELECT
			` + longestOf("first_name", filter) + `,
			` + longestOf("last_name", filter) + `,
			coalesce((
				SELECT city FROM cities
				WHERE EXISTS (SELECT 1 FROM customers c WHERE c.city = cities.city AND ` + filter + `)
				ORDER BY char_length(city) DESC LIMIT 1
			), '')`

	var longest content.Recipient
	err = s.pool.QueryRow(ctx, query, args...).Scan(&longest.FirstName, &longest.LastName, &longest.City)
	if err != nil {
		return content.Recipient{}, fmt.Errorf("find longest values: %w", err)
	}
	return longest, nil
}

// longestOf walks along the index of the lengths until somebody meets the filter.
func longestOf(column, filter string) string {
	return fmt.Sprintf(`coalesce((
				SELECT c.%[1]s FROM customers c WHERE %[2]s
				ORDER BY char_length(c.%[1]s) DESC LIMIT 1
			), '')`, column, filter)
}

// SampleRecipients returns readers in the audience: first the one with the
// longest values, then the oldest ones. It expects a validated rule.
func (s *Segments) SampleRecipients(
	ctx context.Context, rule segment.Rule, readers content.Readers, limit int,
) ([]content.Recipient, error) {
	filter, args, err := buildSegmentFilter(rule, time.Now())
	if err != nil {
		return nil, err
	}
	args = append(args, limit-1, readers.Languages, readers.MainLanguage, readers.Language)
	places := len(args)
	filter = fmt.Sprintf("(%s) AND %s = $%d", filter, textLanguage(places-2, places-1), places)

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
		SELECT first_name, last_name, city FROM others`, filter, places-3)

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

// HasReaders stops at the first customer it finds. It expects a validated rule.
func (s *Segments) HasReaders(ctx context.Context, rule segment.Rule, readers content.Readers) (bool, error) {
	filter, args, err := buildSegmentFilter(rule, time.Now())
	if err != nil {
		return false, err
	}
	args = append(args, readers.Languages, readers.MainLanguage, readers.Language)
	places := len(args)
	query := fmt.Sprintf(`SELECT EXISTS (
		SELECT FROM customers c WHERE (%s) AND %s = $%d
			AND EXISTS (SELECT FROM channel_consents WHERE customer_id = c.id AND granted)
	)`, filter, textLanguage(places-2, places-1), places)

	var exists bool
	if err := s.pool.QueryRow(ctx, query, args...).Scan(&exists); err != nil {
		return false, fmt.Errorf("look for readers: %w", err)
	}
	return exists, nil
}

// textLanguage is content.LanguageFor as SQL, for the customer c. The places
// are those of the available languages and of the main language.
func textLanguage(available, mainLanguage int) string {
	return fmt.Sprintf("CASE WHEN c.language = ANY($%d::text[]) THEN c.language ELSE $%d::text END", available, mainLanguage)
}

// withCities lists every city. It jumps from one to the next in the index,
// instead of reading all customers to find a few names.
const withCities = `
		WITH RECURSIVE jumps AS (
			(SELECT city FROM customers c WHERE ` + notDeleted + ` ORDER BY city LIMIT 1)
			UNION ALL
			SELECT (SELECT c.city FROM customers c WHERE ` + notDeleted + ` AND c.city > jumps.city ORDER BY c.city LIMIT 1)
			FROM jumps WHERE jumps.city IS NOT NULL
		), cities AS (SELECT city FROM jumps WHERE city IS NOT NULL)`

// Vocabulary returns the cities and product categories that exist in the data.
func (s *Segments) Vocabulary(ctx context.Context) (segment.Vocabulary, error) {
	const query = withCities + `
		SELECT
			ARRAY(SELECT city FROM cities ORDER BY city),
			ARRAY(SELECT DISTINCT category FROM products ORDER BY category)`

	var vocabulary segment.Vocabulary
	err := s.pool.QueryRow(ctx, query).Scan(&vocabulary.Cities, &vocabulary.Categories)
	if err != nil {
		return segment.Vocabulary{}, fmt.Errorf("load segment vocabulary: %w", err)
	}
	return vocabulary, nil
}
