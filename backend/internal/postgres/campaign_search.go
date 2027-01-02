package postgres

import (
	"context"
	"encoding/binary"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"smart-campaign-composer/internal/campaign"
)

const (
	isApproved = `c.approved_at IS NOT NULL AND ` + hasStarted
	neverBegan = `c.approved_at IS NOT NULL AND NOT ` + hasStarted
	// isWaiting does not look at the messages of a campaign that has its final
	// numbers.
	isWaiting = `(c.final_messages IS NULL AND ` + isOpen + `)`
)

// states is the only place that knows when a campaign c is in which state. The
// filter and the state of every line come from it, so they cannot disagree.
var states = []struct {
	name      campaign.State
	condition string
}{
	{campaign.StateRequested, awaitsApproval},
	{campaign.StateDraft, `c.approved_at IS NULL AND c.declined = '' AND c.approval_requested_version IS DISTINCT FROM c.version`},
	{campaign.StateDeclined, `c.approved_at IS NULL AND c.declined <> ''`},
	{campaign.StateScheduled, neverBegan + ` AND c.stopped_at IS NULL`},
	{campaign.StateCancelled, neverBegan + ` AND c.stopped_at IS NOT NULL`},
	{campaign.StateSending, isApproved + ` AND c.stopped_at IS NULL AND ` + isWaiting},
	{campaign.StateFinished, isApproved + ` AND c.stopped_at IS NULL AND NOT ` + isWaiting},
	{campaign.StateStopping, isApproved + ` AND c.stopped_at IS NOT NULL AND ` + isWaiting},
	{campaign.StateStopped, isApproved + ` AND c.stopped_at IS NOT NULL AND NOT ` + isWaiting},
}

var stateColumn = func() string {
	var cases strings.Builder
	for _, state := range states {
		fmt.Fprintf(&cases, " WHEN %s THEN '%s'", state.condition, state.name)
	}
	return "CASE" + cases.String() + " END"
}()

// listSettings are for a transaction that reads states of campaigns. Postgres
// expects to read everything, and would spend longer on compiling the query than
// on running it. A plan for any word would not know whether this one is rare. For
// the sorting see inQueueOrder.
const listSettings = `SELECT
	set_config('jit', 'off', true), set_config('plan_cache_mode', 'force_custom_plan', true),
	set_config('enable_sort', 'off', true), set_config('enable_incremental_sort', 'off', true)`

// Search reads the page and the total from one snapshot, so they fit together.
func (c *Campaigns) Search(ctx context.Context, search campaign.Search, pageLength, countTo int) (campaign.Page, error) {
	var page campaign.Page
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, c.pool, options, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, listSettings); err != nil {
			return err
		}
		query := newSearchQuery(search)
		matches, err := query.findMatches(ctx, tx, countTo+1)
		if err != nil {
			return err
		}
		tooMany := len(matches) > countTo
		if !tooMany {
			query = query.among(matches)
		}
		found, err := query.findPage(ctx, tx, search.Cursor, pageLength)
		if err != nil {
			return err
		}
		page = campaign.Page{Previous: found.previous, Next: found.next, Total: min(len(matches), countTo), TotalIsMinimum: tooMany}
		page.Campaigns, err = readSummaries(ctx, tx, found.ids, !search.OldestFirst)
		return err
	})
	if err != nil {
		return campaign.Page{}, fmt.Errorf("search campaigns: %w", err)
	}
	return page, nil
}

func readSummaries(ctx context.Context, tx pgx.Tx, ids []pgtype.UUID, descending bool) ([]campaign.Summary, error) {
	rows, err := tx.Query(ctx, summariesOf("SELECT * FROM campaigns WHERE id = ANY ($1)")+directionOf(descending), ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[campaign.Summary])
}

// Creators includes people who were disabled, because their campaigns stay.
func (c *Campaigns) Creators(ctx context.Context) ([]campaign.Person, error) {
	const query = `
		SELECT username, name FROM users
		WHERE EXISTS (SELECT FROM campaigns WHERE created_by = users.id)
		ORDER BY name COLLATE "tr-x-icu", username`
	rows, err := c.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list creators: %w", err)
	}
	creators, err := pgx.CollectRows(rows, pgx.RowToStructByPos[campaign.Person])
	if err != nil {
		return nil, fmt.Errorf("list creators: %w", err)
	}
	return creators, nil
}

// searchQuery has the conditions for the campaigns c. Values from outside are
// always arguments, never part of the text.
type searchQuery struct {
	conditions  []string
	args        []any
	oldestFirst bool
}

// hasTrigram tells whether the text index can find a text. It knows three
// letters in a row, where the beginning of a word counts as two and its end as one.
var hasTrigram = regexp.MustCompile(`[\pL\pN]{3}|[^\pL\pN][\pL\pN]|[\pL\pN]{2}[^\pL\pN]`)

func newSearchQuery(search campaign.Search) searchQuery {
	query := searchQuery{conditions: []string{"true"}, oldestFirst: search.OldestFirst}
	if search.Text != "" {
		column := "c.brief_folded"
		if !hasTrigram.MatchString(search.Text) {
			// The index cannot help, and Postgres might read all of it. It does
			// not fit an expression, so the briefs are read instead.
			column = "(c.brief_folded || '')"
		}
		query.add(column+" LIKE '%' || fold_letters(?) || '%'", escapeLike(search.Text))
	}
	if len(search.States) > 0 {
		query.conditions = append(query.conditions, anyStateOf(search.States))
	}
	if search.CreatedBy != "" {
		query.add("c.created_by = (SELECT id FROM users WHERE username = ?)", search.CreatedBy)
	}
	// The IDs have an index and nearly the same time. The exact time decides.
	if !search.CreatedFrom.IsZero() {
		query.add("c.created_at >= ?", search.CreatedFrom)
		query.add("c.id > ?", firstIDOf(search.CreatedFrom.Add(-clockTolerance)))
	}
	if !search.CreatedBefore.IsZero() {
		query.add("c.created_at < ?", search.CreatedBefore)
		query.add("c.id < ?", firstIDOf(search.CreatedBefore.Add(clockTolerance)))
	}
	return query
}

// add replaces each question mark with the number of its argument.
func (q *searchQuery) add(condition string, args ...any) {
	for _, arg := range args {
		q.args = append(q.args, arg)
		condition = strings.Replace(condition, "?", "$"+strconv.Itoa(len(q.args)), 1)
	}
	q.conditions = append(q.conditions, condition)
}

// beyond adds the place where the search goes on. It leaves q as it is.
func (q searchQuery) beyond(campaignID string, descending bool) searchQuery {
	q.conditions, q.args = slices.Clone(q.conditions), slices.Clone(q.args)
	if descending {
		q.add("c.id < ?::uuid", campaignID)
	} else {
		q.add("c.id > ?::uuid", campaignID)
	}
	return q
}

func (q searchQuery) where() string { return strings.Join(q.conditions, " AND ") }

// descending is the order of the IDs when walking in this direction.
func (q searchQuery) descending(backwards bool) bool { return q.oldestFirst == backwards }

// foundPage has the campaigns in the order of the search.
type foundPage struct {
	ids            []pgtype.UUID
	previous, next *campaign.Cursor
}

func (q searchQuery) findPage(ctx context.Context, tx pgx.Tx, cursor *campaign.Cursor, length int) (foundPage, error) {
	backwards := cursor != nil && cursor.Backwards
	ids, more, err := q.walk(ctx, tx, cursor, length)
	if err != nil {
		return foundPage{}, err
	}
	if backwards && !more {
		// The beginning is reached. The first page is always full.
		return q.findPage(ctx, tx, nil, length)
	}
	page := foundPage{ids: ids}
	if len(ids) == 0 {
		return page, nil
	}
	first, last := ids[0].String(), ids[len(ids)-1].String()
	before, after := more, more
	if backwards {
		after, err = q.hasMatch(ctx, tx, campaign.Cursor{CampaignID: last})
	} else {
		before = false
		if cursor != nil {
			before, err = q.hasMatch(ctx, tx, campaign.Cursor{CampaignID: first, Backwards: true})
		}
	}
	if before {
		page.previous = &campaign.Cursor{CampaignID: first, Backwards: true}
	}
	if after {
		page.next = &campaign.Cursor{CampaignID: last}
	}
	return page, err
}

// walk reads up to length campaigns from the cursor on, and tells whether there
// are more. They are always in the order of the search.
func (q searchQuery) walk(ctx context.Context, tx pgx.Tx, cursor *campaign.Cursor, length int) ([]pgtype.UUID, bool, error) {
	backwards := cursor != nil && cursor.Backwards
	descending := q.descending(backwards)
	if cursor != nil {
		q = q.beyond(cursor.CampaignID, descending)
	}
	query := fmt.Sprintf("SELECT c.id FROM campaigns c WHERE %s ORDER BY c.id%s LIMIT %d", q.where(), directionOf(descending), length+1)
	rows, err := tx.Query(ctx, query, q.args...)
	if err != nil {
		return nil, false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
	if err != nil {
		return nil, false, err
	}
	more := len(ids) > length
	ids = ids[:min(len(ids), length)]
	if backwards {
		slices.Reverse(ids)
	}
	return ids, more, nil
}

// hasMatch looks for the nearest campaign. EXISTS would ignore the order, and
// Postgres might then begin at the far end.
func (q searchQuery) hasMatch(ctx context.Context, tx pgx.Tx, cursor campaign.Cursor) (bool, error) {
	descending := q.descending(cursor.Backwards)
	q = q.beyond(cursor.CampaignID, descending)
	query := fmt.Sprintf("SELECT count(*) > 0 FROM (SELECT FROM campaigns c WHERE %s ORDER BY c.id%s LIMIT 1) AS nearest", q.where(), directionOf(descending))
	var found bool
	err := tx.QueryRow(ctx, query, q.args...).Scan(&found)
	return found, err
}

// findMatches returns up to limit campaigns, in no order.
func (q searchQuery) findMatches(ctx context.Context, tx pgx.Tx, limit int) ([]pgtype.UUID, error) {
	rows, err := tx.Query(ctx, q.matchesSQL(limit), q.args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
}

func (q searchQuery) matchesSQL(limit int) string {
	return fmt.Sprintf("SELECT c.id FROM campaigns c WHERE %s LIMIT %d", q.where(), limit)
}

// among replaces the conditions with their result. Looking for a few campaigns
// in order, Postgres might otherwise walk through all of them.
func (q searchQuery) among(matches []pgtype.UUID) searchQuery {
	known := searchQuery{oldestFirst: q.oldestFirst}
	known.add("c.id = ANY(?)", matches)
	return known
}

func directionOf(descending bool) string {
	if descending {
		return " DESC"
	}
	return ""
}

func anyStateOf(wanted []campaign.State) string {
	var conditions []string
	for _, state := range states {
		if slices.Contains(wanted, state.name) {
			conditions = append(conditions, "("+state.condition+")")
		}
	}
	return "(" + strings.Join(conditions, " OR ") + ")"
}

func escapeLike(text string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text)
}

// clockTolerance covers the moment between the start of a transaction, which is
// created_at, and the making of the ID.
const clockTolerance = time.Minute

// firstIDOf is the lowest UUIDv7 of this millisecond.
func firstIDOf(at time.Time) pgtype.UUID {
	id := pgtype.UUID{Valid: true}
	binary.BigEndian.PutUint64(id.Bytes[:8], uint64(max(at.UnixMilli(), 0))<<16)
	return id
}
