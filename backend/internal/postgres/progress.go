package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/delivery"
)

// preparing is no status of a message: there is only a recipient so far.
const preparing = "preparing"

// Progress counts the messages of an approved campaign.
func (c *Campaigns) Progress(ctx context.Context, id string) (campaign.Progress, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.Progress{}, err
	}
	phase, err := c.readPhase(ctx, campaignID)
	if err != nil {
		return campaign.Progress{}, err
	}
	if !phase.started && phase.stoppedAt == nil {
		return campaign.Progress{}, nil // Counting would only find waiting messages.
	}

	// One query sees one moment, so a part that becomes messages right now is
	// neither missing nor counted twice.
	const query = `
		SELECT channel, variant, status, coalesce(reason, ''), count(*)
		FROM messages WHERE campaign_id = $1
		GROUP BY channel, variant, status, reason
		UNION ALL
		SELECT channel, variant, CASE WHEN set_aside_at IS NULL THEN '` + preparing + `' ELSE 'failed' END,
			CASE WHEN set_aside_at IS NULL THEN '' ELSE '` + delivery.ReasonNotPrepared + `' END, sum(size)
		FROM recipient_parts WHERE campaign_id = $1
		GROUP BY channel, variant, set_aside_at IS NULL`
	rows, err := c.pool.Query(ctx, query, campaignID)
	if err != nil {
		return campaign.Progress{}, fmt.Errorf("count progress: %w", err)
	}

	all, a, b := newChannels(), newChannels(), newChannels()
	byVariant := map[content.Variant]channelCounts{content.A: a, content.B: b}
	var channel delivery.Channel
	var variant content.Variant
	var status delivery.Status
	var reason string
	var count int
	_, err = pgx.ForEachRow(rows, []any{&channel, &variant, &status, &reason, &count}, func() error {
		addCount(all[channel], status, reason, count)
		addCount(byVariant[variant][channel], status, reason, count)
		return nil
	})
	if err != nil {
		return campaign.Progress{}, fmt.Errorf("count progress: %w", err)
	}
	total := all.channels()
	progress := campaign.Progress{
		Started: phase.started, SMS: total.SMS, Email: total.Email,
		Finished: total.SMS.Open()+total.Email.Open() == 0,
	}
	if progress.Finished {
		// Nothing follows the last event, so it must know of a stop during the count.
		if phase, progress.FinishedAt, err = c.readEnd(ctx, campaignID); err != nil {
			return campaign.Progress{}, err
		}
	}
	progress.Stopped, progress.StoppedAt, progress.StoppedBy = phase.stoppedAt != nil, phase.stoppedAt, phase.stoppedBy
	if phase.testing {
		progress.Variants = &campaign.VariantProgress{A: a.channels(), B: b.channels()}
	}
	return progress, nil
}

type channelCounts map[delivery.Channel]*campaign.ChannelProgress

func newChannels() channelCounts {
	return channelCounts{delivery.SMS: {Reasons: map[string]int{}}, delivery.Email: {Reasons: map[string]int{}}}
}

func (c channelCounts) channels() campaign.ChannelsProgress {
	return campaign.ChannelsProgress{SMS: *c[delivery.SMS], Email: *c[delivery.Email]}
}

// phase says what there is to count.
type phase struct {
	started bool
	// stoppedAt is nil unless somebody has stopped the campaign.
	stoppedAt *time.Time
	stoppedBy *campaign.Person
	// testing is true in an A/B test.
	testing bool
}

// readPhase fails for a draft, which has no messages to count.
func (c *Campaigns) readPhase(ctx context.Context, campaignID pgtype.UUID) (phase, error) {
	query := `
		SELECT approved_at IS NOT NULL, ` + hasStarted + `, stopped_at, ` + personColumn("campaigns", "stopped_by") + `, angle_b <> ''
		FROM campaigns WHERE id = $1`

	var approved bool
	var found phase
	err := c.pool.QueryRow(ctx, query, campaignID).Scan(&approved, &found.started, &found.stoppedAt, &found.stoppedBy, &found.testing)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return phase{}, campaign.ErrNotFound
	case err != nil:
		return phase{}, fmt.Errorf("read phase: %w", err)
	case !approved:
		return phase{}, campaign.ErrNotApproved
	default:
		return found, nil
	}
}

// readEnd reads the phase again, and when the last message was closed. The
// campaign knows that only after a worker has counted it.
func (c *Campaigns) readEnd(ctx context.Context, campaignID pgtype.UUID) (phase, *time.Time, error) {
	found, err := c.readPhase(ctx, campaignID)
	if err != nil || !found.started {
		return found, nil, err
	}
	const query = `
		SELECT coalesce(final_at, (SELECT max(finished_at) FROM messages WHERE campaign_id = campaigns.id))
		FROM campaigns WHERE id = $1`
	var finishedAt *time.Time
	if err := c.pool.QueryRow(ctx, query, campaignID).Scan(&finishedAt); err != nil {
		return phase{}, nil, fmt.Errorf("read end of sending: %w", err)
	}
	return found, finishedAt, nil
}

func addCount(progress *campaign.ChannelProgress, status delivery.Status, reason string, count int) {
	switch status {
	case preparing:
		progress.Preparing += count
		return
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
