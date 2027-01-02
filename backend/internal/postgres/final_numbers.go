package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// countTimeout is for one campaign, which may have millions of messages.
	countTimeout = 30 * time.Second
	// lockNotAvailable is the code of Postgres for a failed NOWAIT.
	lockNotAvailable = "55P03"
)

// isOpen tells whether something can still happen to the campaign c without a
// repair. It reads the start of the queue. Any other index would lead through
// all messages that were sent before, so use it with inQueueOrder or listSettings.
const isOpen = `(
	(SELECT true FROM recipient_parts WHERE campaign_id = c.id AND set_aside_at IS NULL LIMIT 1) IS NOT NULL
	OR (SELECT true FROM messages WHERE status = 'sending' AND lease_until IS NOT NULL AND campaign_id = c.id LIMIT 1) IS NOT NULL
	OR EXISTS (
		SELECT 1 FROM (VALUES ('sms'), ('email')) AS channels (name)
		CROSS JOIN LATERAL (
			SELECT id FROM messages WHERE channel = channels.name AND campaign_id = c.id AND status = 'pending'
			ORDER BY (claims = 0), next_attempt_at, id LIMIT 1
		) AS waiting
	))`

// CountFinished saves the numbers of finished campaigns, so that the list does
// not count their messages every time. One campaign that fails does not hold up
// the others.
func (m *Messages) CountFinished(ctx context.Context) (int, error) {
	finished, err := m.findUncounted(ctx)
	if err != nil {
		return 0, fmt.Errorf("look for finished campaigns: %w", err)
	}
	counted := 0
	var failures []error
	for _, campaignID := range finished {
		saved, err := m.saveFinalNumbers(ctx, campaignID)
		if err != nil {
			failures = append(failures, fmt.Errorf("count campaign %s: %w", campaignID, err))
		}
		if saved {
			counted++
		}
	}
	return counted, errors.Join(failures...)
}

func (m *Messages) findUncounted(ctx context.Context) ([]pgtype.UUID, error) {
	const query = `
		SELECT id FROM campaigns c
		WHERE approved_at IS NOT NULL AND final_messages IS NULL AND NOT ` + isOpen

	var finished []pgtype.UUID
	err := inQueueOrder(ctx, m.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query)
		if err != nil {
			return err
		}
		finished, err = pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
		return err
	})
	return finished, err
}

// saveFinalNumbers counts after it has locked the campaign. Whoever changes a
// finished campaign waits for the lock in forgetFinalNumbers, and then removes
// what was counted without the change. Everything is sent at once, so a worker
// that freezes does not keep the lock.
func (m *Messages) saveFinalNumbers(ctx context.Context, campaignID pgtype.UUID) (bool, error) {
	// It looks again whether the campaign is open, now that nobody can change it.
	const save = `
		UPDATE campaigns campaign SET final_messages = count.messages, final_sent = count.sent, final_at = count.last
		FROM (
			SELECT count(*) AS messages, count(*) FILTER (WHERE status = 'sent') AS sent,
				count(*) FILTER (WHERE status IN ('pending', 'sending')) AS open, max(finished_at) AS last
			FROM messages WHERE campaign_id = $1
		) AS count
		WHERE id = $1 AND approved_at IS NOT NULL AND final_messages IS NULL AND count.open = 0
			AND NOT EXISTS (SELECT 1 FROM recipient_parts WHERE campaign_id = $1 AND set_aside_at IS NULL)`

	ctx, cancel := context.WithTimeout(ctx, countTimeout)
	defer cancel()
	// Postgres runs a batch as one transaction.
	batch := &pgx.Batch{}
	batch.Queue(`SELECT FROM campaigns WHERE id = $1 FOR UPDATE NOWAIT`, campaignID)
	batch.Queue(save, campaignID)
	results := m.pool.SendBatch(ctx, batch)
	defer results.Close()

	if _, err := results.Exec(); err != nil {
		if failure, ok := errors.AsType[*pgconn.PgError](err); ok && failure.Code == lockNotAvailable {
			return false, nil // Somebody counts or changes it right now.
		}
		return false, err
	}
	saved, err := results.Exec()
	if err != nil {
		return false, err
	}
	return saved.RowsAffected() > 0, results.Close()
}

// forgetFinalNumbers belongs into every transaction that changes the messages of
// a campaign that may be finished. The lock waits for a count that is running,
// and the next statement then sees its result. It does not stop other workers.
// The reports keep their numbers until they are counted again.
func forgetFinalNumbers(ctx context.Context, tx pgx.Tx, campaignID pgtype.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT FROM campaigns WHERE id = $1 FOR KEY SHARE`, campaignID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE campaigns SET final_messages = NULL, final_sent = NULL, final_at = NULL, outcomes_final = false
		WHERE id = $1 AND final_messages IS NOT NULL`, campaignID)
	return err
}
