package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
)

// sameEdit is how long an edit may pause and still be shown as one.
const sameEdit = 10 * time.Minute

// newEvent is an entry of the history. Draft is nil when no version was made.
type newEvent struct {
	kind    campaign.EventKind
	version int
	// by is empty when nobody in particular did it.
	by      account.UserID
	details any
	draft   *campaign.Snapshot
}

type noDetails struct{}

// recordEvent belongs into the transaction of the change, which has locked the
// campaign. That makes the numbers safe, and the history complete.
func recordEvent(ctx context.Context, tx pgx.Tx, campaignID pgtype.UUID, event newEvent) error {
	const query = `
		INSERT INTO campaign_events (campaign_id, number, group_start, version, kind, actor_id, details, draft)
		SELECT $1, next.number,
			CASE WHEN $3 = 'edited' AND last.kind = 'edited' AND last.actor_id = $4 AND last.at > clock_timestamp() - $7::interval
				THEN last.group_start ELSE next.number END,
			$2, $3, $4, $5, $6
		FROM (SELECT) AS always
		LEFT JOIN LATERAL (
			SELECT number, group_start, kind, actor_id, at FROM campaign_events WHERE campaign_id = $1 ORDER BY number DESC LIMIT 1
		) last ON true
		CROSS JOIN LATERAL (SELECT coalesce(last.number, 0) + 1 AS number) next`

	if event.details == nil {
		event.details = noDetails{}
	}
	by := pgtype.Text{String: string(event.by), Valid: event.by != ""}
	if _, err := tx.Exec(ctx, query, campaignID, event.version, event.kind, by, event.details, event.draft, sameEdit); err != nil {
		return fmt.Errorf("record event %s: %w", event.kind, err)
	}
	return nil
}

// recordEdit also keeps the draft from before the edit, if nobody has. That
// happens when an older release has saved it.
func recordEdit(ctx context.Context, tx pgx.Tx, campaignID pgtype.UUID, by account.UserID, edit campaign.Edit, updated campaign.Campaign, endedRequest bool) error {
	before := edit.Before.Version
	var known bool
	const isKnown = `SELECT EXISTS (SELECT FROM campaign_events WHERE campaign_id = $1 AND version = $2 AND draft IS NOT NULL)`
	if err := tx.QueryRow(ctx, isKnown, campaignID, before).Scan(&known); err != nil {
		return fmt.Errorf("look for the draft before: %w", err)
	}
	if !known {
		err := recordEvent(ctx, tx, campaignID, newEvent{kind: campaign.EventTrackingStarted, version: before, draft: new(edit.Before.Snapshot())})
		if err != nil {
			return err
		}
	}
	if endedRequest {
		if err := recordEvent(ctx, tx, campaignID, newEvent{kind: campaign.EventRequestEnded, version: before, by: by}); err != nil {
			return err
		}
	}
	event := newEvent{kind: campaign.EventEdited, version: updated.Version, by: by, draft: new(updated.Snapshot())}
	switch {
	case edit.RestoredFrom != 0:
		event.kind, event.details = campaign.EventRestored, map[string]int{"from_version": edit.RestoredFrom}
	case edit.Instructed != nil:
		event.kind, event.details = campaign.EventInstructed, edit.Instructed
	}
	return recordEvent(ctx, tx, campaignID, event)
}

func recordApproval(ctx context.Context, tx pgx.Tx, campaignID pgtype.UUID, by account.UserID, approval campaign.Approval) error {
	accepted := map[string]any{
		"gaps_accepted": approval.GapsAccepted, "everyone_accepted": approval.EveryoneAccepted,
		"groups_accepted": approval.GroupsAccepted, "fallbacks_accepted": append([]string{}, approval.FallbacksAccepted...),
	}
	err := recordEvent(ctx, tx, campaignID, newEvent{kind: campaign.EventApproved, version: approval.Version, by: by, details: accepted})
	if err != nil || approval.ScheduledAt == nil {
		return err
	}
	details := map[string]time.Time{"scheduled_at": approval.ScheduledAt.UTC()}
	return recordEvent(ctx, tx, campaignID, newEvent{kind: campaign.EventScheduled, version: approval.Version, by: by, details: details})
}

// changeOnce runs an update that returns the version, and records the event
// that describe makes of it. An update that finds nothing to do is no event.
func (c *Campaigns) changeOnce(ctx context.Context, campaignID pgtype.UUID, query string, args []any, describe func(version int, started bool) newEvent) error {
	return pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		var version int
		var started bool
		err := tx.QueryRow(ctx, query+` RETURNING version, `+hasStarted, append([]any{campaignID}, args...)...).Scan(&version, &started)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return recordEvent(ctx, tx, campaignID, describe(version, started))
	})
}

// historyQuery walks from group to group, so an edit of a thousand saves costs no
// more than one of a single save. The LIMITs keep Postgres from reading the
// whole history to join it.
const historyQuery = `
	WITH RECURSIVE line AS (
		SELECT 0 AS place, NULL::integer AS number, $2::integer AS first
		UNION ALL
		SELECT line.place + 1, older.number, older.first FROM line
		CROSS JOIN LATERAL (
			SELECT number, CASE WHEN $3 THEN number ELSE group_start END AS first FROM campaign_events
			WHERE campaign_id = $1 AND number < line.first ORDER BY number DESC LIMIT 1
		) older
		WHERE line.place < $4
	)
	SELECT last.number, last.group_start, last.kind, last.version, line.number - line.first + 1, first.at, last.at, last.details,
		(SELECT jsonb_build_object('username', username, 'name', name) FROM users WHERE users.id = last.actor_id),
		last.draft, previous.version, previous.draft, line.first,
		(SELECT language FROM campaigns WHERE id = $1)
	FROM line
	CROSS JOIN LATERAL (SELECT * FROM campaign_events WHERE campaign_id = $1 AND number = line.number LIMIT 1) last
	CROSS JOIN LATERAL (SELECT at, version FROM campaign_events WHERE campaign_id = $1 AND number = line.first LIMIT 1) first
	LEFT JOIN LATERAL (
		SELECT version, draft FROM campaign_events
		WHERE campaign_id = $1 AND version = first.version - 1 AND draft IS NOT NULL AND last.kind IN ('edited', 'restored', 'instructed') LIMIT 1
	) previous ON true
	ORDER BY last.number DESC`

func (c *Campaigns) History(ctx context.Context, id string, request campaign.HistoryRequest, pageLength int) (campaign.History, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.History{}, err
	}
	before := request.Before
	if before == 0 {
		before = 1<<31 - 1
	}
	rows, err := c.pool.Query(ctx, historyQuery, campaignID, before, request.EverySave, pageLength+1)
	if err != nil {
		return campaign.History{}, fmt.Errorf("read history: %w", err)
	}
	firsts := []int{}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (campaign.Event, error) {
		var event campaign.Event
		var after, previous *campaign.Snapshot
		var first int
		var mainLanguage string
		err := row.Scan(&event.Number, &event.GroupStart, &event.Kind, &event.Version, &event.Saves, &event.BeganAt, &event.At, &event.Details,
			&event.By, &after, &event.PreviousVersion, &previous, &first, &mainLanguage)
		if after != nil && previous != nil {
			previous.FillMissing(mainLanguage)
			after.FillMissing(mainLanguage)
			event.Changes = new(campaign.Compare(*previous, *after))
		}
		firsts = append(firsts, first)
		return event, err
	})
	if err != nil {
		return campaign.History{}, fmt.Errorf("read history: %w", err)
	}
	if len(events) == 0 {
		return campaign.History{Events: events}, c.confirmExists(ctx, campaignID)
	}
	history := campaign.History{Events: events}
	if len(events) > pageLength {
		history.Events, history.Before = events[:pageLength], firsts[pageLength-1]
	}
	return history, nil
}

func (c *Campaigns) Revision(ctx context.Context, id string, version int) (campaign.Revision, error) {
	campaignID, err := parseID(id)
	if err != nil {
		return campaign.Revision{}, err
	}
	query := `SELECT version, at, ` + personColumn("campaign_events", "actor_id") + `, draft,
			(SELECT language FROM campaigns WHERE id = $1)
		FROM campaign_events WHERE campaign_id = $1 AND version = $2 AND draft IS NOT NULL`
	var revision campaign.Revision
	var mainLanguage string
	err = c.pool.QueryRow(ctx, query, campaignID, version).Scan(&revision.Version, &revision.At, &revision.By, &revision.Snapshot, &mainLanguage)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := c.confirmExists(ctx, campaignID); err != nil {
			return campaign.Revision{}, err
		}
		return campaign.Revision{}, campaign.ErrRevisionNotFound
	}
	if err != nil {
		return campaign.Revision{}, fmt.Errorf("read revision: %w", err)
	}
	revision.FillMissing(mainLanguage)
	return revision, nil
}

func (c *Campaigns) confirmExists(ctx context.Context, campaignID pgtype.UUID) error {
	var exists bool
	if err := c.pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM campaigns WHERE id = $1)`, campaignID).Scan(&exists); err != nil {
		return fmt.Errorf("look for campaign: %w", err)
	}
	if !exists {
		return campaign.ErrNotFound
	}
	return nil
}
