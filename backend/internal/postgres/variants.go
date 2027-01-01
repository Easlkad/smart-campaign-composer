package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/content"
)

// variantOf divides the customers c into two halves. It depends on nothing
// but the campaign and the customer, so both channels get the same variant,
// while another campaign divides the same customers differently.
func variantOf(campaignID int) string {
	return fmt.Sprintf("CASE WHEN get_byte(sha256(convert_to($%d::uuid::text || c.id::text, 'UTF8')), 0) < 128 THEN 'a' ELSE 'b' END", campaignID)
}

// CountVariants implements campaign.Store.
func (c *Campaigns) CountVariants(ctx context.Context, counted campaign.Campaign) (campaign.VariantCounts, error) {
	recipients, args := `
		SELECT variant, customer_id, channel FROM messages WHERE campaign_id = $1
		UNION ALL
		SELECT variant, unnest(customer_ids), channel FROM recipient_parts WHERE campaign_id = $1`, []any{counted.ID}
	if counted.ApprovedAt == nil {
		filter, filterArgs, err := buildSegmentFilter(counted.Rule, time.Now())
		if err != nil {
			return campaign.VariantCounts{}, err
		}
		args = append(filterArgs, counted.ID)
		recipients = fmt.Sprintf(`
			SELECT %s AS variant, c.id AS customer_id, consent.channel
			FROM customers c
			JOIN channel_consents consent ON consent.customer_id = c.id AND consent.granted
			WHERE %s`, variantOf(len(args)), filter)
	}
	query := `
		SELECT variant, count(DISTINCT customer_id), count(*) FILTER (WHERE channel = 'sms'), count(*) FILTER (WHERE channel = 'email')
		FROM (` + recipients + `) recipients GROUP BY variant`

	rows, err := c.pool.Query(ctx, query, args...)
	if err != nil {
		return campaign.VariantCounts{}, fmt.Errorf("count variants: %w", err)
	}
	counts := map[content.Variant]campaign.VariantCount{}
	var variant content.Variant
	var count campaign.VariantCount
	_, err = pgx.ForEachRow(rows, []any{&variant, &count.People, &count.SMS, &count.Email}, func() error {
		counts[variant] = count
		return nil
	})
	if err != nil {
		return campaign.VariantCounts{}, fmt.Errorf("count variants: %w", err)
	}
	return campaign.VariantCounts{A: counts[content.A], B: counts[content.B]}, nil
}
