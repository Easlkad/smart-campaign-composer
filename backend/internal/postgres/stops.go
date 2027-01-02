package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
)

// cancelStep keeps each transaction short, so sending goes on next to it.
const cancelStep = 1000

// notStopping passes over the messages of stopped campaigns that are still to
// be cancelled. A completed stop has no such messages, which keeps this short.
const notStopping = `campaign_id <> ALL (ARRAY(
	SELECT id FROM campaigns WHERE stopped_at IS NOT NULL AND stop_completed_at IS NULL))`

// Stop only marks the campaign. From then on no message is taken, and the
// workers cancel what is waiting. It does not matter how many messages exist,
// or whether sending has begun. Stopping again changes nothing.
func (c *Campaigns) Stop(ctx context.Context, id string, by account.UserID) (campaign.Campaign, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.Campaign{}, err
	}
	const query = `
		UPDATE campaigns SET stopped_at = now(), stopped_by = $2
		WHERE id = $1 AND approved_at IS NOT NULL AND stopped_at IS NULL`
	err = c.changeOnce(ctx, campaignID, query, []any{by}, func(version int, started bool) newEvent {
		if !started {
			return newEvent{kind: campaign.EventCancelled, version: version, by: by}
		}
		return newEvent{kind: campaign.EventStopped, version: version, by: by}
	})
	if err != nil {
		return campaign.Campaign{}, fmt.Errorf("stop campaign: %w", err)
	}

	current, err := c.Get(ctx, id)
	if err != nil {
		return campaign.Campaign{}, err
	}
	if current.ApprovedAt == nil {
		return campaign.Campaign{}, campaign.ErrNotApproved
	}
	return current, nil
}

// CancelStopped takes one step for every stop that is not completed. All
// progress is in the database, so any worker can go on after a crash.
func (m *Messages) CancelStopped(ctx context.Context) (int, error) {
	const query = `
		SELECT id FROM campaigns
		WHERE stopped_at IS NOT NULL AND stop_completed_at IS NULL
		ORDER BY stopped_at`
	rows, err := m.pool.Query(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("look for stopped campaigns: %w", err)
	}
	stopping, err := pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
	if err != nil {
		return 0, fmt.Errorf("look for stopped campaigns: %w", err)
	}

	total := 0
	for _, campaignID := range stopping {
		cancelled := 0
		for _, channel := range delivery.Channels {
			count, err := m.cancelWaiting(ctx, channel, campaignID)
			if err != nil {
				return total + cancelled, fmt.Errorf("cancel messages: %w", err)
			}
			cancelled += count
		}
		total += cancelled
		if cancelled == 0 {
			if err := m.completeStop(ctx, campaignID); err != nil {
				return total, fmt.Errorf("complete stop: %w", err)
			}
		}
	}
	return total, nil
}

// waitingQuery needs no order, but asks for the one of the queue. Otherwise
// Postgres may choose an index that also holds the finished messages, and every
// step would read them again.
const waitingQuery = `
	SELECT id FROM messages WHERE channel = $1 AND campaign_id = $2 AND status = 'pending'
	ORDER BY (claims = 0), next_attempt_at, id
	LIMIT $3 FOR UPDATE SKIP LOCKED`

func (m *Messages) cancelWaiting(ctx context.Context, channel delivery.Channel, campaignID pgtype.UUID) (int, error) {
	cancelled := 0
	err := inQueueOrder(ctx, m.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, waitingQuery, channel, campaignID, cancelStep)
		if err != nil {
			return err
		}
		waiting, err := pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
		if err != nil {
			return err
		}
		cancelled, err = cancelIfStopped(ctx, tx, waiting)
		return err
	})
	return cancelled, err
}

// completeStop waits for the messages that are being sent right now, and for the
// recipients who have no message yet. Those who were set aside never get one.
func (m *Messages) completeStop(ctx context.Context, campaignID pgtype.UUID) error {
	const query = `
		UPDATE campaigns SET stop_completed_at = now()
		WHERE id = $1 AND stop_completed_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM messages WHERE campaign_id = $1 AND status = 'pending' AND channel = ANY ($2))
			AND NOT EXISTS (SELECT 1 FROM messages WHERE campaign_id = $1 AND status = 'sending')
			AND NOT EXISTS (SELECT 1 FROM recipient_parts WHERE campaign_id = $1 AND set_aside_at IS NULL)`
	_, err := m.pool.Exec(ctx, query, campaignID, delivery.Channels)
	return err
}

type executor interface {
	Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error)
}

// cancelIfStopped closes those of the messages whose campaign was stopped. A
// message that an earlier attempt may have delivered is not called cancelled.
func cancelIfStopped(ctx context.Context, db executor, messageIDs []pgtype.UUID) (int, error) {
	if len(messageIDs) == 0 {
		return 0, nil
	}
	const query = `
		UPDATE messages
		SET status = CASE WHEN reason = ANY ($2) THEN 'unknown' ELSE 'skipped' END,
			reason = CASE WHEN reason = ANY ($2) THEN reason ELSE $3 END,
			lease_until = NULL, finished_at = now()
		WHERE id = ANY ($1) AND status IN ('pending', 'sending')
			AND campaign_id IN (SELECT id FROM campaigns WHERE stopped_at IS NOT NULL)`

	cancelled, err := db.Exec(ctx, query, messageIDs, delivery.DoubtfulReasons, delivery.ReasonCampaignStopped)
	return int(cancelled.RowsAffected()), err
}
