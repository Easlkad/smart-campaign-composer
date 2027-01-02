package postgres

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/report"
)

const (
	reportPageLength = 25
	reportLines      = 5
)

// Reports reads what CountOutcomes has written. It never counts messages.
type Reports struct {
	pool *pgxpool.Pool
}

func NewReports(pool *pgxpool.Pool) *Reports {
	return &Reports{pool: pool}
}

// read shows one moment to all queries of a report.
func (r *Reports) read(ctx context.Context, name string, queries func(pgx.Tx) error) error {
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, r.pool, options, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, listSettings); err != nil {
			return err
		}
		return queries(tx)
	})
	if err != nil {
		return fmt.Errorf("report %s: %w", name, err)
	}
	return nil
}

func (r *Reports) Summary(ctx context.Context, period report.Period) (report.Summary, error) {
	var summary report.Summary
	err := r.read(ctx, "summary", func(tx pgx.Tx) error {
		freshness, err := readFreshness(ctx, tx)
		if err != nil {
			return err
		}
		campaigns, err := countReported(ctx, tx, period)
		if err != nil {
			return err
		}
		const query = `
			SELECT day, channel, outcome, reason, sum(count)::bigint FROM campaign_outcomes
			WHERE day BETWEEN $1 AND $2
			GROUP BY day, channel, outcome, reason`
		rows, err := tx.Query(ctx, query, period.Previous().From, period.To)
		if err != nil {
			return err
		}
		counts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[report.Count])
		summary = report.Summarize(period, counts, campaigns, freshness)
		return err
	})
	return summary, err
}

func countReported(ctx context.Context, tx pgx.Tx, period report.Period) (report.Campaigns, error) {
	const query = `
		SELECT count(*) FILTER (WHERE current), count(*) FILTER (WHERE previous) FROM (
			SELECT bool_or(day >= $2) AS current, bool_or(day < $2) AS previous FROM campaign_outcomes
			WHERE day BETWEEN $1 AND $3
			GROUP BY campaign_id
		) reported`
	var campaigns report.Campaigns
	err := tx.QueryRow(ctx, query, period.Previous().From, period.From, period.To).Scan(&campaigns.Current, &campaigns.Previous)
	return campaigns, err
}

// readFreshness passes over the campaigns whose numbers are final.
func readFreshness(ctx context.Context, tx pgx.Tx) (report.Freshness, error) {
	const query = `
		SELECT coalesce(min(counted_at), now()), count(*) FILTER (WHERE counted_at IS NULL)
		FROM campaigns LEFT JOIN campaign_counts ON campaign_id = id
		WHERE NOT outcomes_final AND ` + hasOutcomes
	var freshness report.Freshness
	err := tx.QueryRow(ctx, query).Scan(&freshness.AsOf, &freshness.Uncounted)
	return freshness, err
}

func (r *Reports) Campaigns(ctx context.Context, period report.Period, cursor *campaign.Cursor) (report.Page, error) {
	var page report.Page
	err := r.read(ctx, "campaigns", func(tx pgx.Tx) error {
		freshness, err := readFreshness(ctx, tx)
		if err != nil {
			return err
		}
		found, err := newReportQuery(period).findPage(ctx, tx, cursor, reportPageLength)
		if err != nil {
			return err
		}
		page = report.Page{AsOf: freshness.AsOf, Previous: found.previous, Next: found.next}
		page.Campaigns, err = readOutcomes(ctx, tx, period, found.ids)
		return err
	})
	return page, err
}

// newReportQuery passes over campaigns from after the period, which are many
// when the period is long ago.
func newReportQuery(period report.Period) searchQuery {
	query := searchQuery{}
	query.add("EXISTS (SELECT FROM campaign_outcomes o WHERE o.campaign_id = c.id AND o.day BETWEEN ? AND ?)", period.From, period.To)
	query.add("c.id < ?", firstIDOf(period.To.AddDate(0, 0, 1).Add(clockTolerance)))
	return query
}

// readOutcomes returns the campaigns in the order of their IDs here.
func readOutcomes(ctx context.Context, tx pgx.Tx, period report.Period, ids []pgtype.UUID) ([]report.CampaignOutcomes, error) {
	query := `
		SELECT c.id, ` + briefColumn + `, ` + stateColumn + `, o.last_day, o.channel, o.outcome, o.count
		FROM (
			SELECT campaign_id, channel, outcome, sum(count)::bigint AS count, max(day)::text AS last_day
			FROM campaign_outcomes WHERE campaign_id = ANY ($1) AND day BETWEEN $2 AND $3
			GROUP BY campaign_id, channel, outcome
		) o JOIN campaigns c ON c.id = o.campaign_id`
	rows, err := tx.Query(ctx, query, ids, period.From, period.To)
	if err != nil {
		return nil, err
	}
	campaigns := make([]report.CampaignOutcomes, len(ids))
	var id pgtype.UUID
	var brief, lastDay string
	var state campaign.State
	var channel delivery.Channel
	var outcome report.Outcome
	var count int
	_, err = pgx.ForEachRow(rows, []any{&id, &brief, &state, &lastDay, &channel, &outcome, &count}, func() error {
		line := &campaigns[slices.Index(ids, id)]
		line.ID, line.Brief, line.State, line.LastDay = id.String(), brief, state, max(line.LastDay, lastDay)
		line.Add(channel, outcome, count)
		return nil
	})
	return campaigns, err
}

// Current needs no count of messages either: a single waiting message tells
// that a campaign is still being sent.
func (r *Reports) Current(ctx context.Context) (report.Current, error) {
	var current report.Current
	err := r.read(ctx, "current campaigns", func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&current.AsOf); err != nil {
			return err
		}
		var err error
		sending := []campaign.State{campaign.StateSending, campaign.StateStopping}
		if current.Sending, err = readGroup(ctx, tx, sending, "coalesce(c.scheduled_at, c.approved_at) DESC", "approved_at"); err != nil {
			return err
		}
		if current.Awaiting, err = readGroup(ctx, tx, []campaign.State{campaign.StateRequested}, "c.approval_requested_at", "approval_requested_at"); err != nil {
			return err
		}
		current.Scheduled, err = readGroup(ctx, tx, []campaign.State{campaign.StateScheduled}, "c.scheduled_at", "scheduled_at")
		return err
	})
	return current, err
}

// readGroup fills only the named time, and counts beyond the lines that it returns.
func readGroup(ctx context.Context, tx pgx.Tx, states []campaign.State, order, timeColumn string) (report.Group, error) {
	timeIn := func(column string) string {
		if column == timeColumn {
			return "c." + column
		}
		return "NULL::timestamptz"
	}
	query := fmt.Sprintf(`
		SELECT c.total, c.id::text, %s, %s, %s, %s, %s
		FROM (SELECT c.*, count(*) OVER () AS total FROM campaigns c WHERE %s ORDER BY %s, c.id LIMIT %d) c
		ORDER BY %s, c.id`,
		briefColumn, stateColumn, timeIn("approved_at"), timeIn("approval_requested_at"), timeIn("scheduled_at"),
		anyStateOf(states), order, reportLines, order)
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return report.Group{}, err
	}
	group := report.Group{Campaigns: []report.Line{}}
	var line report.Line
	_, err = pgx.ForEachRow(rows, []any{&group.Total, &line.ID, &line.Brief, &line.State, &line.ApprovedAt, &line.RequestedAt, &line.ScheduledAt}, func() error {
		group.Campaigns = append(group.Campaigns, line)
		return nil
	})
	return group, err
}
