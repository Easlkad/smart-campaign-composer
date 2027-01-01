package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/delivery"
)

// inQueueOrder runs queries that read the start of the queue. The index has the
// right order already. But while the statistics do not know a new campaign,
// Postgres expects a single message, and might use another index and sort the
// whole campaign for every batch.
func inQueueOrder(ctx context.Context, pool *pgxpool.Pool, read func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('enable_sort', 'off', true), set_config('enable_incremental_sort', 'off', true)`); err != nil {
			return fmt.Errorf("keep the order of the queue: %w", err)
		}
		return read(tx)
	})
}

// firstDue is the start of one campaign's queue. A message that was taken
// before goes first, as soon as its pause is over. Messages of the future do
// not slow it down, because the index ends the search at now().
func firstDue(campaign string) string {
	return `WHERE channel = $1 AND campaign_id = ` + campaign + ` AND status = 'pending' AND next_attempt_at <= now()
	ORDER BY (claims = 0), next_attempt_at, id`
}

// campaignOrder is the complete order of the queue's index, which no other
// index has.
const campaignOrder = `campaign_id, (claims = 0), next_attempt_at, id`

// dueCampaigns lists the campaigns with a message to send. It jumps from one
// campaign to the next in the index, so it does not matter how many messages
// wait or how many campaigns are finished. EXISTS would ignore the order of the
// queue, and Postgres might then read a whole campaign.
var dueCampaigns = `
	WITH RECURSIVE waiting AS (
		(SELECT campaign_id FROM messages WHERE channel = $1 AND status = 'pending' ORDER BY ` + campaignOrder + ` LIMIT 1)
		UNION ALL
		SELECT (
			SELECT campaign_id FROM messages
			WHERE channel = $1 AND status = 'pending' AND campaign_id > waiting.campaign_id
			ORDER BY ` + campaignOrder + ` LIMIT 1
		) FROM waiting WHERE campaign_id IS NOT NULL
	)
	SELECT campaign_id FROM waiting
	WHERE campaign_id IS NOT NULL AND ` + notStopping + `
		AND (SELECT count(*) > 0 FROM (SELECT 1 FROM messages ` + firstDue("waiting.campaign_id") + ` LIMIT 1) AS first)`

var claimQuery = `
	WITH due AS (SELECT id FROM messages ` + firstDue("$2") + ` LIMIT $3 FOR UPDATE SKIP LOCKED)
	UPDATE messages m
	SET status = 'sending', claims = claims + 1, lease_until = now() + $4::interval,
		first_attempt_at = coalesce(first_attempt_at, now())
	FROM due WHERE m.id = due.id
	RETURNING m.id, m.campaign_id, m.customer_id, m.language, m.variant, m.claims, m.attempts,
		extract(epoch FROM now() - m.first_attempt_at)::float8`

// claimDue divides the places of a batch equally between the campaigns, so a
// small campaign does not wait until a big one is finished. What a campaign
// cannot use goes to the others.
func claimDue(ctx context.Context, tx pgx.Tx, channel delivery.Channel, places int) ([]claimedRow, error) {
	campaigns, err := drawCampaigns(ctx, tx, channel, places)
	if err != nil {
		return nil, err
	}
	var claimed []claimedRow
	for len(campaigns) > 0 && len(claimed) < places {
		var unfinished []pgtype.UUID
		for i, campaignID := range campaigns {
			share := divideUp(places-len(claimed), len(campaigns)-i)
			rows, err := claimFrom(ctx, tx, channel, campaignID, share)
			if err != nil {
				return nil, err
			}
			claimed = append(claimed, rows...)
			if len(rows) == share {
				unfinished = append(unfinished, campaignID)
			}
		}
		campaigns = unfinished
	}
	return claimed, nil
}

// drawCampaigns returns at most one campaign for each place. Chance decides who
// gets a place when there are too few, and the larger share when they cannot be
// divided. So everybody's turn comes without anyone keeping count of it.
func drawCampaigns(ctx context.Context, tx pgx.Tx, channel delivery.Channel, places int) ([]pgtype.UUID, error) {
	rows, err := tx.Query(ctx, dueCampaigns+` ORDER BY random() LIMIT $2`, channel, places)
	if err != nil {
		return nil, fmt.Errorf("list due campaigns: %w", err)
	}
	campaigns, err := pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
	if err != nil {
		return nil, fmt.Errorf("list due campaigns: %w", err)
	}
	return campaigns, nil
}

// claimFrom lets several workers take messages at the same time: SKIP LOCKED
// passes over the rows that another worker is taking right now.
func claimFrom(ctx context.Context, tx pgx.Tx, channel delivery.Channel, campaignID pgtype.UUID, limit int) ([]claimedRow, error) {
	if limit == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, claimQuery, channel, campaignID, limit, delivery.Lease)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[claimedRow])
}

func divideUp(places, campaigns int) int {
	return (places + campaigns - 1) / campaigns
}
