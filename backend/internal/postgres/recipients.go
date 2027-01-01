package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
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

	args = append(args, approved.ID, partSize, approved.TextLanguages(), approved.Language)
	places := len(args)
	variant := "'a'"
	if approved.AngleB != "" {
		variant = variantOf(places - 3)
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
		SELECT coalesce(sum(size), 0), coalesce(sum(size) FILTER (WHERE language <> ALL ($%[3]d)), 0) FROM saved`,
		places-3, places-2, places-1, textLanguage(places-1, places), filter, variant)

	var recipients, withoutText int
	if err := tx.QueryRow(ctx, query, args...).Scan(&recipients, &withoutText); err != nil {
		return fmt.Errorf("save recipients: %w", err)
	}
	if recipients == 0 {
		return campaign.ErrNoRecipients
	}
	if withoutText > 0 {
		// Somebody has joined the audience since the service checked it.
		return &campaign.MissingTextsError{Languages: []string{approved.Language}}
	}
	return nil
}

// prepareQuery removes a part and writes its messages in a single statement, so
// after a crash the part is either still there or completely done. Every
// campaign's first part goes before anybody's second one, and a small campaign
// does not wait for a big one. The messages of a stopped campaign are closed
// from the beginning. A customer who was deleted meanwhile is left out.
const prepareQuery = `
	WITH part AS (
		DELETE FROM recipient_parts WHERE id = (
			SELECT id FROM recipient_parts ORDER BY position, id LIMIT 1 FOR UPDATE SKIP LOCKED
		) RETURNING *
	), prepared AS (
		INSERT INTO messages (campaign_id, customer_id, channel, language, variant, next_attempt_at, status, reason, finished_at)
		SELECT part.campaign_id, customer.id, part.channel, part.language, part.variant,
			coalesce(campaign.scheduled_at, campaign.approved_at),
			CASE WHEN campaign.stopped_at IS NULL THEN 'pending' ELSE 'skipped' END,
			CASE WHEN campaign.stopped_at IS NOT NULL THEN $1 END,
			CASE WHEN campaign.stopped_at IS NOT NULL THEN now() END
		FROM part
		JOIN campaigns campaign ON campaign.id = part.campaign_id
		CROSS JOIN LATERAL unnest(part.customer_ids) AS recipient (id)
		JOIN customers customer ON customer.id = recipient.id
		RETURNING status
	)
	SELECT count(*), count(*) FILTER (WHERE status = 'skipped') FROM prepared`

func (m *Messages) Prepare(ctx context.Context) (delivery.Prepared, error) {
	var prepared delivery.Prepared
	err := m.pool.QueryRow(ctx, prepareQuery, delivery.ReasonCampaignStopped).Scan(&prepared.Messages, &prepared.Cancelled)
	if err != nil {
		return delivery.Prepared{}, fmt.Errorf("prepare messages: %w", err)
	}
	return prepared, nil
}
