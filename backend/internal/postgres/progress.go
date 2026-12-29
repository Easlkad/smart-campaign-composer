package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
)

// Progress counts the messages of an approved campaign.
func (c *Campaigns) Progress(ctx context.Context, id string) (campaign.Progress, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.Progress{}, err
	}
	started, stopped, err := c.readPhase(ctx, campaignID)
	if err != nil {
		return campaign.Progress{}, err
	}
	if !started && !stopped {
		return campaign.Progress{}, nil // Counting would only find waiting messages.
	}

	const query = `
		SELECT channel, status, coalesce(reason, ''), count(*)
		FROM messages WHERE campaign_id = $1
		GROUP BY channel, status, reason`
	rows, err := c.pool.Query(ctx, query, campaignID)
	if err != nil {
		return campaign.Progress{}, fmt.Errorf("count progress: %w", err)
	}

	channels := map[delivery.Channel]*campaign.ChannelProgress{
		delivery.SMS:   {Reasons: map[string]int{}},
		delivery.Email: {Reasons: map[string]int{}},
	}
	var channel delivery.Channel
	var status delivery.Status
	var reason string
	var count int
	_, err = pgx.ForEachRow(rows, []any{&channel, &status, &reason, &count}, func() error {
		addCount(channels[channel], status, reason, count)
		return nil
	})
	if err != nil {
		return campaign.Progress{}, fmt.Errorf("count progress: %w", err)
	}
	sms, email := *channels[delivery.SMS], *channels[delivery.Email]
	return campaign.Progress{
		Started: started, SMS: sms, Email: email, Finished: sms.Waiting+email.Waiting == 0, Stopped: stopped,
	}, nil
}

// readPhase fails for a draft, which has no messages to count.
func (c *Campaigns) readPhase(ctx context.Context, campaignID pgtype.UUID) (started, stopped bool, err error) {
	const query = `SELECT approved_at IS NOT NULL, ` + hasStarted + `, stopped_at IS NOT NULL FROM campaigns WHERE id = $1`

	var approved bool
	err = c.pool.QueryRow(ctx, query, campaignID).Scan(&approved, &started, &stopped)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return false, false, campaign.ErrNotFound
	case err != nil:
		return false, false, fmt.Errorf("read phase: %w", err)
	case !approved:
		return false, false, campaign.ErrNotApproved
	default:
		return started, stopped, nil
	}
}

func addCount(progress *campaign.ChannelProgress, status delivery.Status, reason string, count int) {
	switch status {
	case delivery.Sent:
		progress.Sent += count
		return
	case delivery.Failed:
		progress.Failed += count
	case delivery.Skipped:
		progress.Skipped += count
	case delivery.Unknown:
		progress.Unknown += count
	default:
		// The reason of a waiting message is only the reason of its delay.
		progress.Waiting += count
		return
	}
	progress.Reasons[reason] += count
}
