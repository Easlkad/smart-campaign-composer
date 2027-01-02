package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/campaign"
)

// partSize keeps the work on one part short: about 20 ms.
const partSize = 1000

// saveRecipients fixes who gets the campaign, in which language and with which
// variant. This is much faster than writing the messages themselves, which
// Prepare does afterwards.
func saveRecipients(ctx context.Context, tx pgx.Tx, approved campaign.Campaign) error {
	filter, args, err := buildSegmentFilter(approved.Rule, *approved.ApprovedAt)
	if err != nil {
		return err
	}

	args = append(args, approved.ID, partSize, approved.TextLanguages(), approved.Language, approved.UnpairedLanguages())
	places := len(args)
	variant := "'a'"
	if approved.AngleB != "" {
		variant = variantOf(places - 4)
	}
	query := fmt.Sprintf(`
		WITH recipients AS (
			SELECT c.id, consent.channel, %[4]s AS language, %[6]s AS variant
			FROM customers c
			JOIN channel_consents consent ON consent.customer_id = c.id AND consent.granted
			WHERE %[5]s
		), numbered AS (
			SELECT *, (row_number() OVER (PARTITION BY channel, language, variant) - 1) / $%[2]d::int AS position
			FROM recipients
		), saved AS (
			INSERT INTO recipient_parts (campaign_id, channel, language, variant, position, customer_ids)
			SELECT $%[1]d::uuid, channel, language, variant, position, array_agg(id)
			FROM numbered GROUP BY channel, language, variant, position
			RETURNING language, size
		)
		SELECT coalesce(sum(size), 0), coalesce(sum(size) FILTER (WHERE language <> ALL ($%[3]d)), 0),
			coalesce(array_agg(DISTINCT language) FILTER (WHERE language = ANY ($%[7]d)), '{}')
		FROM saved`,
		places-4, places-3, places-2, textLanguage(places-2, places-1), filter, variant, places)

	var recipients, withoutText int
	var withoutB []string
	if err := tx.QueryRow(ctx, query, args...).Scan(&recipients, &withoutText, &withoutB); err != nil {
		return fmt.Errorf("save recipients: %w", err)
	}
	if recipients == 0 {
		return campaign.ErrNoRecipients
	}
	if withoutText > 0 {
		// Somebody has joined the audience since the service checked it.
		return &campaign.MissingTextsError{Languages: []string{approved.Language}}
	}
	if len(withoutB) > 0 {
		return &campaign.MissingVariantError{Languages: withoutB} // Half of them would get an empty message.
	}
	return nil
}
