package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/segment"
)

const campaignColumns = `id::text, brief, unsupported, rule, sms, email_subject, email_body, version, created_at, approved_at, gaps_accepted, scheduled_at, stopped_at`

// hasStarted stays false when a campaign was stopped before its start.
const hasStarted = `(scheduled_at IS NULL OR scheduled_at <= coalesce(stopped_at, now()))`

// Campaigns implements campaign.Store.
type Campaigns struct {
	pool *pgxpool.Pool
}

func NewCampaigns(pool *pgxpool.Pool) *Campaigns {
	return &Campaigns{pool: pool}
}

func (c *Campaigns) Create(ctx context.Context, origin campaign.Origin, draft campaign.Draft) (campaign.Campaign, error) {
	const query = `
		INSERT INTO campaigns (brief, unsupported, rule, sms, email_subject, email_body)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING ` + campaignColumns

	created, err := scanCampaign(c.pool.QueryRow(ctx, query,
		origin.Brief, origin.Unsupported, draft.Rule, draft.Content.SMS, draft.Content.EmailSubject, draft.Content.EmailBody))
	if err != nil {
		return campaign.Campaign{}, fmt.Errorf("create campaign: %w", err)
	}
	return created, nil
}

func (c *Campaigns) Get(ctx context.Context, id string) (campaign.Campaign, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.Campaign{}, err
	}

	const query = `SELECT ` + campaignColumns + ` FROM campaigns WHERE id = $1`
	found, err := scanCampaign(c.pool.QueryRow(ctx, query, campaignID))
	if errors.Is(err, pgx.ErrNoRows) {
		return campaign.Campaign{}, campaign.ErrNotFound
	}
	if err != nil {
		return campaign.Campaign{}, fmt.Errorf("get campaign: %w", err)
	}
	if found.ApprovedAt != nil {
		found.Messages, err = c.countMessages(ctx, campaignID)
	}
	return found, err
}

// List counts the messages of the listed campaigns only. IDs are ordered by
// the time they were made.
func (c *Campaigns) List(ctx context.Context, limit int) ([]campaign.Summary, error) {
	const query = `
		SELECT c.id::text, left(c.brief, 200), c.created_at, c.approved_at, c.scheduled_at, c.stopped_at, ` + hasStarted + `,
			count.all_messages, count.waiting, count.sent
		FROM (SELECT * FROM campaigns ORDER BY id DESC LIMIT $1) c
		CROSS JOIN LATERAL (
			SELECT
				count(*) AS all_messages,
				count(*) FILTER (WHERE status IN ('pending', 'sending')) AS waiting,
				count(*) FILTER (WHERE status = 'sent') AS sent
			FROM messages WHERE campaign_id = c.id
		) count
		ORDER BY c.id DESC`

	rows, err := c.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	summaries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[campaign.Summary])
	if err != nil {
		return nil, fmt.Errorf("read campaign list: %w", err)
	}
	return summaries, nil
}

func (c *Campaigns) countMessages(ctx context.Context, campaignID pgtype.UUID) (campaign.MessageCount, error) {
	const query = `
		SELECT count(*) FILTER (WHERE channel = 'sms'), count(*) FILTER (WHERE channel = 'email')
		FROM messages WHERE campaign_id = $1`

	var count campaign.MessageCount
	if err := c.pool.QueryRow(ctx, query, campaignID).Scan(&count.SMS, &count.Email); err != nil {
		return campaign.MessageCount{}, fmt.Errorf("count messages: %w", err)
	}
	return count, nil
}

func (c *Campaigns) Update(ctx context.Context, id string, version int, draft campaign.Draft, unsupported []segment.Gap) (campaign.Campaign, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.Campaign{}, err
	}

	// The conditions make reading, comparing and writing a single step.
	const query = `
		UPDATE campaigns
		SET rule = $3, sms = $4, email_subject = $5, email_body = $6, unsupported = $7, version = version + 1
		WHERE id = $1 AND version = $2 AND approved_at IS NULL
		RETURNING ` + campaignColumns

	updated, err := scanCampaign(c.pool.QueryRow(ctx, query, campaignID, version,
		draft.Rule, draft.Content.SMS, draft.Content.EmailSubject, draft.Content.EmailBody, unsupported))
	if errors.Is(err, pgx.ErrNoRows) {
		return campaign.Campaign{}, c.explainMissedUpdate(ctx, id)
	}
	if err != nil {
		return campaign.Campaign{}, fmt.Errorf("update campaign: %w", err)
	}
	return updated, nil
}

func (c *Campaigns) explainMissedUpdate(ctx context.Context, id string) error {
	current, err := c.Get(ctx, id)
	if err != nil {
		return err
	}
	if current.ApprovedAt != nil {
		return campaign.ErrAlreadyApproved
	}
	return campaign.ErrVersionConflict
}

// Approve marks the campaign and queues its messages in one transaction, so
// there is never an approved campaign without messages or the other way round.
func (c *Campaigns) Approve(ctx context.Context, id string, approval campaign.Approval) (campaign.Campaign, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.Campaign{}, err
	}

	err = pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		approved, err := markApproved(ctx, tx, campaignID, approval)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // Somebody else was faster. The campaign is read below.
		}
		if err != nil {
			return err
		}
		return queueMessages(ctx, tx, approved)
	})
	if err != nil {
		return campaign.Campaign{}, fmt.Errorf("approve campaign: %w", err)
	}

	current, err := c.Get(ctx, id)
	if err != nil {
		return campaign.Campaign{}, err
	}
	if err := current.ConfirmApproval(approval); err != nil {
		return campaign.Campaign{}, err
	}
	return current, nil
}

// markApproved locks the row. A second approval waits here for the first one
// and then finds no draft anymore.
func markApproved(ctx context.Context, tx pgx.Tx, campaignID pgtype.UUID, approval campaign.Approval) (campaign.Campaign, error) {
	const query = `
		UPDATE campaigns SET approved_at = now(), gaps_accepted = $3, scheduled_at = $4
		WHERE id = $1 AND version = $2 AND approved_at IS NULL
		RETURNING ` + campaignColumns

	return scanCampaign(tx.QueryRow(ctx, query, campaignID, approval.Version, approval.GapsAccepted, approval.ScheduledAt))
}

// queueMessages makes the messages due at the scheduled time. The queue itself
// is the timer.
func queueMessages(ctx context.Context, tx pgx.Tx, approved campaign.Campaign) error {
	filter, args, err := buildSegmentFilter(approved.Rule, *approved.ApprovedAt)
	if err != nil {
		return err
	}

	args = append(args, approved.ID, approved.ScheduledAt)
	query := fmt.Sprintf(`
		INSERT INTO messages (campaign_id, customer_id, channel, next_attempt_at)
		SELECT $%d::uuid, c.id, consent.channel, coalesce($%d::timestamptz, now())
		FROM customers c
		JOIN channel_consents consent ON consent.customer_id = c.id AND consent.granted
		WHERE %s`, len(args)-1, len(args), filter)

	inserted, err := tx.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("queue messages: %w", err)
	}
	if inserted.RowsAffected() == 0 {
		return campaign.ErrNoRecipients
	}
	return nil
}

func scanCampaign(row pgx.Row) (campaign.Campaign, error) {
	var c campaign.Campaign
	err := row.Scan(&c.ID, &c.Brief, &c.Unsupported, &c.Rule, &c.Content.SMS, &c.Content.EmailSubject, &c.Content.EmailBody,
		&c.Version, &c.CreatedAt, &c.ApprovedAt, &c.GapsAccepted, &c.ScheduledAt, &c.StoppedAt)
	return c, err
}

// parseID treats a malformed ID like one that does not exist.
func parseID(id string) (pgtype.UUID, error) {
	var parsed pgtype.UUID
	if err := parsed.Scan(id); err != nil {
		return pgtype.UUID{}, campaign.ErrNotFound
	}
	return parsed, nil
}
