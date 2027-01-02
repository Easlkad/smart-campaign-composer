package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/report"
)

const (
	outcomeInterval = time.Minute
	// outcomeRest is how many times longer than a round the pause after it is.
	// It keeps the load on the database low, however many messages there are.
	outcomeRest = 20
	// outcomeBudget is the time for finished campaigns in a round. After an
	// update there may be thousands, and the running ones must not wait for them.
	outcomeBudget = outcomeInterval / outcomeRest
	// outcomeLease lets another worker go on when this one is lost. When it is
	// only slow, both count, which takes time but does no harm.
	outcomeLease = 5 * time.Minute
	// serializationFailure is the code of Postgres for a change by somebody else
	// since the beginning of the transaction.
	serializationFailure = "40001"
)

// hasOutcomes is false as long as the start is ahead. Before it there is nothing
// to count, unless the campaign was stopped.
const hasOutcomes = `(approved_at IS NOT NULL AND (stopped_at IS NOT NULL OR ` + hasStarted + `))`

type openCampaign struct {
	ID       pgtype.UUID
	Finished bool
}

// CountOutcomes counts for the reports what became of the messages. Only one
// worker at a time does it, about once a minute. One campaign that fails does
// not hold up the others.
func (m *Messages) CountOutcomes(ctx context.Context) (int, error) {
	begun, err := m.beginRound(ctx)
	if err != nil || !begun {
		return 0, err
	}
	startedAt := time.Now()
	counted, err := m.countOpenCampaigns(ctx, startedAt.Add(outcomeBudget))
	took := time.Since(startedAt)
	return counted, errors.Join(err, m.endRound(ctx, max(outcomeInterval-took, outcomeRest*took)))
}

func (m *Messages) beginRound(ctx context.Context) (bool, error) {
	begun, err := m.pool.Exec(ctx, `UPDATE outcome_rounds SET due_at = now() + $1::interval WHERE due_at <= now()`, outcomeLease)
	if err != nil {
		return false, fmt.Errorf("begin to count outcomes: %w", err)
	}
	return begun.RowsAffected() > 0, nil
}

func (m *Messages) endRound(ctx context.Context, pause time.Duration) error {
	if _, err := m.pool.Exec(ctx, `UPDATE outcome_rounds SET due_at = now() + $1::interval`, pause); err != nil {
		return fmt.Errorf("end the count of outcomes: %w", err)
	}
	return nil
}

// countOpenCampaigns counts every running campaign, and finished ones until the
// deadline.
func (m *Messages) countOpenCampaigns(ctx context.Context, deadline time.Time) (int, error) {
	// A finished campaign that always fails must not always be the first.
	const query = `
		SELECT id, final_messages IS NOT NULL AS finished FROM campaigns
		WHERE NOT outcomes_final AND ` + hasOutcomes + `
		ORDER BY finished, random()`
	rows, err := m.pool.Query(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("look for campaigns to count: %w", err)
	}
	open, err := pgx.CollectRows(rows, pgx.RowToStructByPos[openCampaign])
	if err != nil {
		return 0, fmt.Errorf("look for campaigns to count: %w", err)
	}
	counted := 0
	var failures []error
	for _, campaign := range open {
		if ctx.Err() != nil || campaign.Finished && time.Now().After(deadline) {
			break
		}
		err := m.saveOutcomes(ctx, campaign)
		switch {
		case err == nil:
			counted++
		case !isTakenBySomebody(err):
			failures = append(failures, fmt.Errorf("count outcomes of campaign %s: %w", campaign.ID, err))
		}
	}
	return counted, errors.Join(failures...)
}

// isTakenBySomebody means that the next round will do.
func isTakenBySomebody(err error) bool {
	failure, ok := errors.AsType[*pgconn.PgError](err)
	return ok && (failure.Code == lockNotAvailable || failure.Code == serializationFailure)
}

// saveOutcomes replaces the old numbers in one transaction, so a report never
// misses them. A finished campaign is locked like in saveFinalNumbers: a late
// result waits, and then takes outcomes_final back. A running one is not locked,
// because its next count comes anyway. All statements see the same moment, so a
// slow count cannot replace a newer one, which may be the last.
func (m *Messages) saveOutcomes(ctx context.Context, campaign openCampaign) error {
	const (
		lock = `SELECT FROM campaigns WHERE id = $1 FOR UPDATE NOWAIT`
		// It comes first, so a second worker that counts the same campaign fails here.
		saveTime = `
			INSERT INTO campaign_counts (campaign_id, counted_at, waiting_sms, waiting_email) VALUES ($1, now(), $2, $3)
			ON CONFLICT (campaign_id) DO UPDATE SET
				counted_at = excluded.counted_at, waiting_sms = excluded.waiting_sms, waiting_email = excluded.waiting_email`
		forget = `DELETE FROM campaign_outcomes WHERE campaign_id = $1`
		close  = `UPDATE campaigns SET outcomes_final = true WHERE id = $1 AND final_messages IS NOT NULL`
	)
	ctx, cancel := context.WithTimeout(ctx, countTimeout)
	defer cancel()
	return pgx.BeginTxFunc(ctx, m.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		if campaign.Finished {
			if _, err := tx.Exec(ctx, lock, campaign.ID); err != nil {
				return err
			}
		}
		outcomes, waiting, err := countOutcomes(ctx, tx, campaign.ID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, saveTime, campaign.ID, waiting[delivery.SMS], waiting[delivery.Email]); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, forget, campaign.ID); err != nil {
			return err
		}
		columns := []string{"campaign_id", "day", "channel", "outcome", "reason", "count"}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"campaign_outcomes"}, columns, pgx.CopyFromSlice(len(outcomes), func(i int) ([]any, error) {
			o := outcomes[i]
			return []any{campaign.ID, o.Day, string(o.Channel), string(o.Outcome), o.Reason, int64(o.Count)}, nil
		}))
		if err != nil || !campaign.Finished {
			return err
		}
		_, err = tx.Exec(ctx, close, campaign.ID)
		return err
	})
}

// countOutcomes reads all messages of the campaign once. Recipients without a
// message are waiting too, or have failed when they were set aside.
func countOutcomes(ctx context.Context, tx pgx.Tx, campaignID pgtype.UUID) ([]report.Count, map[delivery.Channel]int, error) {
	const query = `
		SELECT (finished_at AT TIME ZONE '` + report.TimeZone + `')::date, channel,
			CASE WHEN status IN ('pending', 'sending') THEN '' WHEN status = 'skipped' AND reason = $2 THEN 'cancelled' ELSE status END AS outcome,
			CASE WHEN status NOT IN ('pending', 'sending') THEN coalesce(reason, '') ELSE '' END, count(*)
		FROM messages WHERE campaign_id = $1
		GROUP BY 1, 2, 3, 4
		UNION ALL
		SELECT (set_aside_at AT TIME ZONE '` + report.TimeZone + `')::date, channel,
			CASE WHEN set_aside_at IS NULL THEN '' ELSE 'failed' END, CASE WHEN set_aside_at IS NULL THEN '' ELSE $3 END, sum(size)
		FROM recipient_parts WHERE campaign_id = $1
		GROUP BY 1, 2, 3, 4`

	// Helpers would take the processors that sending needs.
	if _, err := tx.Exec(ctx, `SET LOCAL max_parallel_workers_per_gather = 0`); err != nil {
		return nil, nil, err
	}
	rows, err := tx.Query(ctx, query, campaignID, delivery.ReasonCampaignStopped, delivery.ReasonNotPrepared)
	if err != nil {
		return nil, nil, err
	}
	var outcomes []report.Count
	waiting := map[delivery.Channel]int{}
	var day pgtype.Date
	var count report.Count
	_, err = pgx.ForEachRow(rows, []any{&day, &count.Channel, &count.Outcome, &count.Reason, &count.Count}, func() error {
		if count.Outcome == "" {
			waiting[count.Channel] += count.Count
			return nil
		}
		count.Day = day.Time
		outcomes = append(outcomes, count)
		return nil
	})
	return outcomes, waiting, err
}
