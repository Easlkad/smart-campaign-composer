package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/compose"
)

// personColumn is NULL when nobody is known.
func personColumn(campaigns, column string) string {
	return `(SELECT jsonb_build_object('username', username, 'name', name) FROM users WHERE users.id = ` + campaigns + `.` + column + `)`
}

// requestColumns are NULL when the request was for an older version.
func requestColumns(campaigns string) string {
	return requestedAt(campaigns) + `, ` + ifRequested(campaigns) + personColumn(campaigns, "approval_requested_by") + ` END`
}

func requestedAt(campaigns string) string {
	return ifRequested(campaigns) + campaigns + `.approval_requested_at END`
}

func ifRequested(campaigns string) string {
	return `CASE WHEN ` + campaigns + `.approval_requested_version = ` + campaigns + `.version THEN `
}

var campaignColumns = `
	id::text, brief, language, unsupported, rule,
	(
		SELECT coalesce(jsonb_agg(to_jsonb(text) ORDER BY text.language <> campaigns.language, text.language, text.variant), '[]')
		FROM (SELECT language, variant, sms, email_subject, email_body, written_for, edited, recheck FROM campaign_contents WHERE campaign_id = campaigns.id) text
	),
	angle_b, languages, instructions, version, created_at, approved_at, gaps_accepted, fallbacks_accepted, scheduled_at, stopped_at, declined,
	CASE WHEN approved_at IS NOT NULL AND ` + hasStarted + ` THEN coalesce(scheduled_at, approved_at) END,
	CASE WHEN ` + hasStarted + ` THEN final_at END,
	` + personColumn("campaigns", "created_by") + `, ` +
	personColumn("campaigns", "approved_by") + `, ` + personColumn("campaigns", "stopped_by") + `, ` +
	requestColumns("campaigns")

var getCampaignQuery = `SELECT ` + campaignColumns + ` FROM campaigns WHERE id = $1`

// awaitsApproval is the condition of an index.
const awaitsApproval = `approval_requested_version = version AND approved_at IS NULL AND declined = ''`

// hasStarted stays false when a campaign was stopped before its start.
const hasStarted = `(scheduled_at IS NULL OR scheduled_at <= coalesce(stopped_at, now()))`

// Campaigns implements campaign.Store.
type Campaigns struct {
	pool *pgxpool.Pool
}

func NewCampaigns(pool *pgxpool.Pool) *Campaigns {
	return &Campaigns{pool: pool}
}

func (c *Campaigns) Create(ctx context.Context, by account.UserID, origin campaign.Origin, draft campaign.Draft) (campaign.Campaign, error) {
	const query = `INSERT INTO campaigns (brief, language, unsupported, rule, angle_b, created_by, languages) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`

	var created campaign.Campaign
	err := pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		var campaignID pgtype.UUID
		err := tx.QueryRow(ctx, query, origin.Brief, origin.Language, origin.Unsupported, draft.Rule, draft.AngleB, by, draft.Languages).Scan(&campaignID)
		if err != nil {
			return err
		}
		if created, err = writeTexts(ctx, tx, campaignID, draft.Texts); err != nil {
			return err
		}
		return recordEvent(ctx, tx, campaignID, newEvent{kind: campaign.EventCreated, version: created.Version, by: by, draft: new(created.Snapshot())})
	})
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

	found, err := scanCampaign(c.pool.QueryRow(ctx, getCampaignQuery, campaignID))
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

// summariesOf describes the campaigns that a query selects, in the order of
// their IDs and so of their creation. It counts only the messages of approved
// campaigns that are not finished. Drafts have none, and finished campaigns have
// their numbers, see CountFinished.
func summariesOf(campaigns string) string {
	return `
		SELECT c.id::text, ` + stateColumn + `, left(c.brief, 200), c.created_at, c.approved_at, c.scheduled_at, c.stopped_at, c.declined, ` + hasStarted + `,
			coalesce(c.final_messages, count.all_messages) + unprepared.size, count.waiting + unprepared.open,
			coalesce(c.final_sent, count.sent), ` + personColumn("c", "created_by") + `, ` + requestColumns("c") + `
		FROM (` + campaigns + `) c
		CROSS JOIN LATERAL (
			SELECT
				count(*) AS all_messages,
				count(*) FILTER (WHERE status IN ('pending', 'sending')) AS waiting,
				count(*) FILTER (WHERE status = 'sent') AS sent
			FROM messages WHERE campaign_id = c.id AND c.approved_at IS NOT NULL AND c.final_messages IS NULL
		) count
		CROSS JOIN LATERAL (
			SELECT coalesce(sum(size), 0) AS size, coalesce(sum(size) FILTER (WHERE set_aside_at IS NULL), 0) AS open
			FROM recipient_parts WHERE campaign_id = c.id
		) unprepared
		ORDER BY c.id`
}

// List adds the requests that wait longest, which may be for old campaigns.
func (c *Campaigns) List(ctx context.Context, limit int) ([]campaign.Summary, error) {
	query := summariesOf(`
		SELECT * FROM campaigns WHERE id IN (
			(SELECT id FROM campaigns ORDER BY id DESC LIMIT $1)
			UNION
			(SELECT id FROM campaigns WHERE `+awaitsApproval+` ORDER BY approval_requested_at LIMIT $1)
		)`) + ` DESC`

	var summaries []campaign.Summary
	err := pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		// Postgres expects to count everything, and would spend longer on
		// compiling the query than on running it.
		if _, err := tx.Exec(ctx, `SELECT set_config('jit', 'off', true)`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, query, limit)
		if err != nil {
			return err
		}
		summaries, err = pgx.CollectRows(rows, pgx.RowToStructByPos[campaign.Summary])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list campaigns: %w", err)
	}
	return summaries, nil
}

func (c *Campaigns) countMessages(ctx context.Context, campaignID pgtype.UUID) (campaign.MessageCount, error) {
	const query = `
		SELECT coalesce(sum(size) FILTER (WHERE channel = 'sms'), 0), coalesce(sum(size) FILTER (WHERE channel = 'email'), 0)
		FROM (
			SELECT channel, count(*) AS size FROM messages WHERE campaign_id = $1 GROUP BY channel
			UNION ALL
			SELECT channel, size FROM recipient_parts WHERE campaign_id = $1
		) counted`

	var count campaign.MessageCount
	if err := c.pool.QueryRow(ctx, query, campaignID).Scan(&count.SMS, &count.Email); err != nil {
		return campaign.MessageCount{}, fmt.Errorf("count messages: %w", err)
	}
	return count, nil
}

func (c *Campaigns) Update(ctx context.Context, id string, by account.UserID, edit campaign.Edit) (campaign.Campaign, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.Campaign{}, err
	}

	// The conditions make reading, comparing and writing a single step. The
	// row stays locked while the texts change, so an approval sees all or none.
	// Postgres checks them again after it has waited for a request.
	query := `
		UPDATE campaigns SET rule = $3, unsupported = $4, angle_b = $5, languages = $7, instructions = $8, version = version + 1
		WHERE id = $1 AND version = $2 AND approved_at IS NULL AND ` + requestedAt("campaigns") + ` IS NOT DISTINCT FROM $6
		RETURNING coalesce(old.approval_requested_version = old.version, false) AND declined = ''`

	var updated campaign.Campaign
	err = pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		after := edit.After
		var endedRequest bool
		err := tx.QueryRow(ctx, query, campaignID, edit.Before.Version, after.Rule, after.Unsupported, after.AngleB, edit.KnownRequest.At, after.Languages, after.Instructions).Scan(&endedRequest)
		if err != nil {
			return err
		}
		if updated, err = writeTexts(ctx, tx, campaignID, after.Texts); err != nil {
			return err
		}
		return recordEdit(ctx, tx, campaignID, by, edit, updated, endedRequest)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return campaign.Campaign{}, c.explainMissedUpdate(ctx, id, edit)
	}
	if err != nil {
		return campaign.Campaign{}, fmt.Errorf("update campaign: %w", err)
	}
	return updated, nil
}

// writeTexts replaces every text of a campaign and returns the result.
func writeTexts(ctx context.Context, tx pgx.Tx, campaignID pgtype.UUID, texts []campaign.Text) (campaign.Campaign, error) {
	if _, err := tx.Exec(ctx, "DELETE FROM campaign_contents WHERE campaign_id = $1", campaignID); err != nil {
		return campaign.Campaign{}, fmt.Errorf("delete old texts: %w", err)
	}
	columns := []string{"campaign_id", "language", "variant", "sms", "email_subject", "email_body", "written_for", "edited", "recheck"}
	err := copyRows(ctx, tx, "campaign_contents", columns, texts, func(text campaign.Text) []any {
		return []any{campaignID, text.Language, text.Variant, text.SMS, text.EmailSubject, text.EmailBody, text.WrittenFor, text.Edited, text.Recheck}
	})
	if err != nil {
		return campaign.Campaign{}, err
	}
	return scanCampaign(tx.QueryRow(ctx, getCampaignQuery, campaignID))
}

func (c *Campaigns) explainMissedUpdate(ctx context.Context, id string, edit campaign.Edit) error {
	current, err := c.Get(ctx, id)
	if err != nil {
		return err
	}
	if current.ApprovedAt != nil {
		return campaign.ErrAlreadyApproved
	}
	if current.Version != edit.Before.Version {
		return campaign.ErrVersionConflict
	}
	return campaign.ErrRequestChanged
}

// Decline may meet an approval. Whichever locks the row first wins.
func (c *Campaigns) Decline(ctx context.Context, id string, by account.UserID, reason compose.DeclineReason) error {
	campaignID, err := parseID(id)
	if err != nil {
		return err
	}
	const query = `UPDATE campaigns SET declined = $2 WHERE id = $1 AND approved_at IS NULL AND declined = ''`
	err = c.changeOnce(ctx, campaignID, query, []any{reason}, func(version int, _ bool) newEvent {
		return newEvent{kind: campaign.EventDeclined, version: version, by: by, details: map[string]compose.DeclineReason{"reason": reason}}
	})
	if err != nil {
		return fmt.Errorf("decline campaign: %w", err)
	}
	return nil
}

// RequestApproval may meet an edit, an approval or another request. Whichever
// locks the row first wins.
func (c *Campaigns) RequestApproval(ctx context.Context, id string, by account.UserID, version int) (campaign.Campaign, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.Campaign{}, err
	}
	const query = `
		UPDATE campaigns SET approval_requested_at = now(), approval_requested_by = $3, approval_requested_version = version
		WHERE id = $1 AND version = $2 AND approved_at IS NULL AND declined = ''
			AND approval_requested_version IS DISTINCT FROM version`
	err = c.changeOnce(ctx, campaignID, query, []any{version, by}, func(version int, _ bool) newEvent {
		return newEvent{kind: campaign.EventApprovalRequested, version: version, by: by}
	})
	if err != nil {
		return campaign.Campaign{}, fmt.Errorf("request approval: %w", err)
	}
	current, err := c.Get(ctx, id)
	if err != nil {
		return campaign.Campaign{}, err
	}
	if err := current.ConfirmRequest(version); err != nil {
		return campaign.Campaign{}, err
	}
	return current, nil
}

// Approve marks the campaign and saves its recipients in one transaction, so
// there is never an approved campaign without recipients or the other way
// round. The workers turn the recipients into messages.
func (c *Campaigns) Approve(ctx context.Context, id string, by account.UserID, approval campaign.Approval) (campaign.Campaign, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.Campaign{}, err
	}

	err = pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		approved, err := markApproved(ctx, tx, campaignID, by, approval)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // Somebody else was faster. The campaign is read below.
		}
		if err != nil {
			return err
		}
		if err := recordApproval(ctx, tx, campaignID, by, approval); err != nil {
			return err
		}
		return saveRecipients(ctx, tx, approved)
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
func markApproved(ctx context.Context, tx pgx.Tx, campaignID pgtype.UUID, by account.UserID, approval campaign.Approval) (campaign.Campaign, error) {
	query := `
		UPDATE campaigns SET approved_at = now(), approved_by = $6, gaps_accepted = $3, scheduled_at = $4, fallbacks_accepted = coalesce($5::text[], '{}')
		WHERE id = $1 AND version = $2 AND approved_at IS NULL AND declined = ''
		RETURNING ` + campaignColumns

	return scanCampaign(tx.QueryRow(ctx, query, campaignID, approval.Version, approval.GapsAccepted, approval.ScheduledAt, approval.FallbacksAccepted, by))
}

func scanCampaign(row pgx.Row) (campaign.Campaign, error) {
	var c campaign.Campaign
	err := row.Scan(&c.ID, &c.Brief, &c.Language, &c.Unsupported, &c.Rule, &c.Texts,
		&c.AngleB, &c.Languages, &c.Instructions, &c.Version, &c.CreatedAt, &c.ApprovedAt, &c.GapsAccepted, &c.FallbacksAccepted, &c.ScheduledAt, &c.StoppedAt, &c.Declined,
		&c.SendingStartedAt, &c.SendingFinishedAt,
		&c.CreatedBy, &c.ApprovedBy, &c.StoppedBy, &c.RequestedAt, &c.RequestedBy)
	c.FillMissing(c.Language)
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
