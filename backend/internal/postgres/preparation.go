package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"smart-campaign-composer/internal/delivery"
)

const (
	// maxDataFailures is small: wrong data does not get better by waiting. Two
	// more attempts cover a customer who is being deleted at the same time.
	maxDataFailures = 3
	// maxFailures allows about an hour for everything else, like a slow database.
	maxFailures = 65
	// maxSalvageSteps keeps the search for the people who break a part short.
	maxSalvageSteps = 100
	// failureTimeout is for noting a failure, when the time of the attempt
	// itself is over.
	failureTimeout = 2 * time.Second
)

// recipientPart is some recipients of one campaign, without their IDs.
type recipientPart struct {
	ID         pgtype.UUID
	CampaignID pgtype.UUID
	Size       int
	Failures   int
}

// Prepare turns one part into messages. Removing the part and writing its
// messages is one transaction, so after a crash the part is either still there
// or completely done. A part that fails comes back later and does not hold up
// the others, which a *delivery.PartError tells.
func (m *Messages) Prepare(ctx context.Context) (delivery.Prepared, error) {
	var part recipientPart
	var prepared delivery.Prepared
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var err error
		if part, err = takePart(ctx, tx); err != nil {
			return err
		}
		prepared, err = writePart(ctx, tx, part)
		return err
	})
	switch {
	case err == nil:
		return prepared, nil
	case errors.Is(err, pgx.ErrNoRows):
		return delivery.Prepared{}, nil
	case !part.ID.Valid || errors.Is(ctx.Err(), context.Canceled):
		return delivery.Prepared{}, fmt.Errorf("prepare messages: %w", err)
	default:
		return m.dealWithFailure(ctx, part, err)
	}
}

// takePart gives every campaign's first part before anybody's second one, so a
// small campaign does not wait for a big one.
func takePart(ctx context.Context, tx pgx.Tx) (recipientPart, error) {
	const query = `
		SELECT id, campaign_id, size, failures FROM recipient_parts
		WHERE set_aside_at IS NULL AND retry_at <= now()
		ORDER BY position, id LIMIT 1 FOR UPDATE SKIP LOCKED`
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return recipientPart{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[recipientPart])
}

func writePart(ctx context.Context, tx pgx.Tx, part recipientPart) (delivery.Prepared, error) {
	prepared, err := writeMessages(ctx, tx, part, span{1, part.Size})
	if err != nil {
		return delivery.Prepared{}, err
	}
	return prepared, removePart(ctx, tx, part.ID)
}

// span is a range of people within a part, both ends included.
type span struct{ first, last int }

// writeMessages closes the messages of a stopped campaign from the beginning. A
// customer who was deleted meanwhile is left out. The campaign may have been
// finished, when somebody has repaired a part that was set aside.
//
// The queue is ordered by time, so everybody's place in the list for their text
// becomes a microsecond. Parts with different texts are then sent by turns, not
// one after the other. Nobody waits longer for it: a channel sends one message
// in 10,000 microseconds.
func writeMessages(ctx context.Context, tx pgx.Tx, part recipientPart, people span) (delivery.Prepared, error) {
	const query = `
		WITH prepared AS (
			INSERT INTO messages (campaign_id, customer_id, channel, language, variant, next_attempt_at, status, reason, finished_at)
			SELECT part.campaign_id, customer.id, part.channel, part.language, part.variant,
				coalesce(campaign.scheduled_at, campaign.approved_at)
					+ (part.position * $5::bigint + $2::int - 1 + recipient.place) * interval '1 microsecond',
				CASE WHEN campaign.stopped_at IS NULL THEN 'pending' ELSE 'skipped' END,
				CASE WHEN campaign.stopped_at IS NOT NULL THEN $4 END,
				CASE WHEN campaign.stopped_at IS NOT NULL THEN now() END
			FROM recipient_parts part
			JOIN campaigns campaign ON campaign.id = part.campaign_id
			CROSS JOIN LATERAL unnest(part.customer_ids[$2::int:$3::int]) WITH ORDINALITY AS recipient (id, place)
			JOIN customers customer ON customer.id = recipient.id
			WHERE part.id = $1
			RETURNING status
		)
		SELECT count(*), count(*) FILTER (WHERE status = 'skipped') FROM prepared`

	var prepared delivery.Prepared
	if err := forgetFinalNumbers(ctx, tx, part.CampaignID); err != nil {
		return prepared, err
	}
	err := tx.QueryRow(ctx, query, part.ID, people.first, people.last, delivery.ReasonCampaignStopped, partSize).
		Scan(&prepared.Messages, &prepared.Cancelled)
	return prepared, err
}

func removePart(ctx context.Context, tx pgx.Tx, partID pgtype.UUID) error {
	_, err := tx.Exec(ctx, `DELETE FROM recipient_parts WHERE id = $1`, partID)
	return err
}

// dealWithFailure decides what becomes of a part that was not written.
func (m *Messages) dealWithFailure(ctx context.Context, part recipientPart, cause error) (delivery.Prepared, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failureTimeout)
	defer cancel()

	part.Failures++
	failure := &delivery.PartError{
		PartID: part.ID.String(), CampaignID: part.CampaignID.String(), Failures: part.Failures, Cause: cause,
	}
	if isDataError(cause) && part.Failures >= maxDataFailures {
		prepared, setAside, err := m.salvage(ctx, part, cause)
		if err == nil {
			failure.SetAside = setAside
			return prepared, failure
		}
		failure.Cause = fmt.Errorf("salvage: %w", err)
	}
	if part.Failures >= maxFailures {
		failure.SetAside = part.Size
	}
	if err := m.postpone(ctx, part, failure); err != nil {
		return delivery.Prepared{}, fmt.Errorf("postpone part: %w", errors.Join(err, cause))
	}
	return delivery.Prepared{}, failure
}

// postpone counts a failure only once, when two workers report the same one.
func (m *Messages) postpone(ctx context.Context, part recipientPart, failure *delivery.PartError) error {
	const query = `
		UPDATE recipient_parts
		SET failures = $2, retry_at = now() + $3::interval, last_error = $4,
			set_aside_at = CASE WHEN $5 THEN now() END
		WHERE id = $1 AND failures = $2 - 1 AND set_aside_at IS NULL`
	_, err := m.pool.Exec(ctx, query,
		part.ID, part.Failures, delivery.RetryPause(part.Failures), describeFailure(failure.Cause), failure.SetAside > 0)
	return err
}

// salvage writes the messages of everybody but the few people who break the
// part, and sets only those aside. It finds them by halving. When there are too
// many, it gives up on the rest, because then something else is wrong.
func (m *Messages) salvage(ctx context.Context, part recipientPart, cause error) (delivery.Prepared, int, error) {
	var total delivery.Prepared
	var broken []int32
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		const lock = `SELECT id FROM recipient_parts WHERE id = $1 AND failures = $2 - 1 AND set_aside_at IS NULL FOR UPDATE`
		if err := tx.QueryRow(ctx, lock, part.ID, part.Failures).Scan(&part.ID); err != nil {
			return err
		}
		waiting := []span{{1, part.Size}}
		for step := 0; len(waiting) > 0 && step < maxSalvageSteps; step++ {
			people := waiting[len(waiting)-1]
			waiting = waiting[:len(waiting)-1]
			prepared, err := tryMessages(ctx, tx, part, people)
			switch {
			case err == nil:
				total.Messages += prepared.Messages
				total.Cancelled += prepared.Cancelled
			case !isDataError(err):
				return err
			case people.first == people.last:
				broken = append(broken, int32(people.first))
			default:
				middle := (people.first + people.last) / 2
				waiting = append(waiting, span{middle + 1, people.last}, span{people.first, middle})
			}
		}
		for _, people := range waiting {
			for place := people.first; place <= people.last; place++ {
				broken = append(broken, int32(place))
			}
		}
		if len(broken) == 0 {
			return removePart(ctx, tx, part.ID)
		}
		return setAside(ctx, tx, part, broken, cause)
	})
	return total, len(broken), err
}

// tryMessages undoes only its own work when it fails.
func tryMessages(ctx context.Context, tx pgx.Tx, part recipientPart, people span) (delivery.Prepared, error) {
	var prepared delivery.Prepared
	err := pgx.BeginFunc(ctx, tx, func(attempt pgx.Tx) error {
		var err error
		prepared, err = writeMessages(ctx, attempt, part, people)
		return err
	})
	return prepared, err
}

// setAside keeps the people at these places of the part, and nobody else.
func setAside(ctx context.Context, tx pgx.Tx, part recipientPart, places []int32, cause error) error {
	const query = `
		UPDATE recipient_parts
		SET failures = $2, last_error = $3, set_aside_at = now(),
			customer_ids = ARRAY(SELECT customer_ids[place] FROM unnest($4::int[]) AS place)
		WHERE id = $1`
	_, err := tx.Exec(ctx, query, part.ID, part.Failures, describeFailure(cause), places)
	return err
}

// isDataError is true for the two classes of errors that come from the values
// themselves: invalid data and violated constraints.
func isDataError(err error) bool {
	failure, ok := errors.AsType[*pgconn.PgError](err)
	return ok && (strings.HasPrefix(failure.Code, "22") || strings.HasPrefix(failure.Code, "23"))
}

// describeFailure leaves out the details of Postgres, which contain values.
func describeFailure(err error) string {
	if failure, ok := errors.AsType[*pgconn.PgError](err); ok {
		return failure.Code + ": " + failure.Message
	}
	return err.Error()
}
