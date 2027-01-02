package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/delivery"
)

// Messages implements delivery.Queue.
type Messages struct {
	pool *pgxpool.Pool
}

func NewMessages(pool *pgxpool.Pool) *Messages {
	return &Messages{pool: pool}
}

// claimedRow is a message before its customer has been checked.
type claimedRow struct {
	ID              pgtype.UUID
	CampaignID      pgtype.UUID
	CustomerID      pgtype.UUID
	Language        string
	Variant         content.Variant
	Claims          int
	Attempts        int
	RetryingSeconds float64
}

// customerState is what a customer looks like right now.
type customerState struct {
	recipient content.Recipient
	address   string
	// known is false for a deleted customer.
	known     bool
	consent   bool
	inSegment bool
}

func (s customerState) reasonToSkip() string {
	switch {
	case !s.known:
		return delivery.ReasonCustomerDeleted
	case !s.consent:
		return delivery.ReasonNoConsent
	case !s.inSegment:
		return delivery.ReasonLeftSegment
	default:
		return ""
	}
}

func (m *Messages) HasDue(ctx context.Context, channel delivery.Channel) (bool, error) {
	var due bool
	err := inQueueOrder(ctx, m.pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) > 0 FROM (`+dueCampaigns+` LIMIT 1) AS first`, channel).Scan(&due)
	})
	if err != nil {
		return false, fmt.Errorf("look for due messages: %w", err)
	}
	return due, nil
}

func (m *Messages) Claim(ctx context.Context, channel delivery.Channel, limit int) (delivery.Batch, error) {
	var batch delivery.Batch
	err := inQueueOrder(ctx, m.pool, func(tx pgx.Tx) error {
		claimed, err := claimDue(ctx, tx, channel, limit)
		if err != nil {
			return err
		}
		for campaignID, rows := range groupByCampaign(claimed) {
			checked, err := checkCustomers(ctx, tx, channel, campaignID, rows)
			if err != nil {
				return err
			}
			batch.Messages = append(batch.Messages, checked.Messages...)
			batch.Skipped = append(batch.Skipped, checked.Skipped...)
		}
		return nil
	})
	if err != nil {
		return delivery.Batch{}, fmt.Errorf("claim messages: %w", err)
	}
	return batch, nil
}

func groupByCampaign(rows []claimedRow) map[pgtype.UUID][]claimedRow {
	groups := map[pgtype.UUID][]claimedRow{}
	for _, row := range rows {
		groups[row.CampaignID] = append(groups[row.CampaignID], row)
	}
	return groups
}

// checkCustomers is the last check before sending. It closes the messages of
// customers who may not get them anymore.
func checkCustomers(ctx context.Context, tx pgx.Tx, channel delivery.Channel, campaignID pgtype.UUID, claimed []claimedRow) (delivery.Batch, error) {
	approved, err := scanCampaign(tx.QueryRow(ctx, getCampaignQuery, campaignID))
	if err != nil {
		return delivery.Batch{}, fmt.Errorf("read campaign: %w", err)
	}
	type textKey struct {
		language string
		variant  content.Variant
	}
	texts := map[textKey]content.Content{}
	for _, text := range approved.Texts {
		texts[textKey{text.Language, text.Variant}] = text.Content
	}
	if approved.StoppedAt != nil {
		return cancelClaimed(ctx, tx, claimed)
	}
	customers, err := readCustomers(ctx, tx, channel, approved, claimed)
	if err != nil {
		return delivery.Batch{}, fmt.Errorf("read customers: %w", err)
	}

	var batch delivery.Batch
	for _, row := range claimed {
		customer := customers[row.CustomerID]
		if reason := customer.reasonToSkip(); reason != "" {
			if err := skip(ctx, tx, row.ID, reason); err != nil {
				return delivery.Batch{}, fmt.Errorf("skip message: %w", err)
			}
			batch.Skipped = append(batch.Skipped, reason)
			continue
		}
		batch.Messages = append(batch.Messages, delivery.Message{
			ID:          row.ID.String(),
			Channel:     channel,
			To:          customer.address,
			Content:     texts[textKey{row.Language, row.Variant}],
			Recipient:   customer.recipient,
			Claims:      row.Claims,
			Attempts:    row.Attempts,
			RetryingFor: time.Duration(row.RetryingSeconds * float64(time.Second)),
		})
	}
	return batch, nil
}

// cancelClaimed is for a campaign that was stopped while its messages were
// being taken.
func cancelClaimed(ctx context.Context, tx pgx.Tx, claimed []claimedRow) (delivery.Batch, error) {
	var batch delivery.Batch
	ids := make([]pgtype.UUID, len(claimed))
	for i, row := range claimed {
		ids[i] = row.ID
		batch.Skipped = append(batch.Skipped, delivery.ReasonCampaignStopped)
	}
	if _, err := cancelIfStopped(ctx, tx, ids); err != nil {
		return delivery.Batch{}, fmt.Errorf("cancel message: %w", err)
	}
	return batch, nil
}

func readCustomers(
	ctx context.Context, tx pgx.Tx, channel delivery.Channel, approved campaign.Campaign, claimed []claimedRow,
) (map[pgtype.UUID]customerState, error) {
	filter, args, err := buildSegmentFilter(approved.Rule, *approved.ApprovedAt)
	if err != nil {
		return nil, err
	}

	ids := make([]pgtype.UUID, len(claimed))
	for i, row := range claimed {
		ids[i] = row.CustomerID
	}
	args = append(args, channel, ids)
	query := fmt.Sprintf(`
		SELECT c.id, c.first_name, c.last_name, c.city,
			CASE $%[1]d::text WHEN 'sms' THEN c.phone ELSE c.email END,
			%[4]s,
			EXISTS (
				SELECT 1 FROM channel_consents consent
				WHERE consent.customer_id = c.id AND consent.channel = $%[1]d::text AND consent.granted
			),
			(%[3]s)
		FROM customers c
		WHERE c.id = ANY($%[2]d::uuid[])`, len(args)-1, len(args), filter, notDeleted)

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	customers := map[pgtype.UUID]customerState{}
	var id pgtype.UUID
	var customer customerState
	_, err = pgx.ForEachRow(rows, []any{
		&id, &customer.recipient.FirstName, &customer.recipient.LastName, &customer.recipient.City,
		&customer.address, &customer.known, &customer.consent, &customer.inSegment,
	}, func() error {
		customers[id] = customer
		return nil
	})
	return customers, err
}

func skip(ctx context.Context, tx pgx.Tx, messageID pgtype.UUID, reason string) error {
	const query = `
		UPDATE messages SET status = 'skipped', reason = $2, lease_until = NULL, finished_at = now()
		WHERE id = $1`
	_, err := tx.Exec(ctx, query, messageID, reason)
	return err
}

// Finish ignores a result when the message has been taken again since then.
// A late result may still replace "unknown", because it is better informed.
// A retry keeps a doubtful reason: the message may have arrived, whatever
// happened after that. It is cancelled when the campaign was stopped meanwhile.
func (m *Messages) Finish(ctx context.Context, message delivery.Message, result delivery.Result) error {
	const query = `
		UPDATE messages
		SET status = $3,
			reason = CASE WHEN $3 = 'pending' AND reason = ANY ($7) THEN reason ELSE nullif($4, '') END,
			attempts = attempts + $5, lease_until = NULL,
			next_attempt_at = now() + $6::interval,
			finished_at = CASE WHEN $3 = 'pending' THEN NULL ELSE now() END
		WHERE id = $1 AND claims = $2 AND status IN ('sending', 'unknown')
		RETURNING id, campaign_id, old.status`

	usedAttempts := 0
	if result.UsedAttempt {
		usedAttempts = 1
	}
	_, err := m.changeAndCancel(ctx, query,
		message.ID, message.Claims, result.Status, result.Reason, usedAttempts, result.RetryIn, delivery.DoubtfulReasons)
	if err != nil {
		return fmt.Errorf("finish message: %w", err)
	}
	return nil
}

func (m *Messages) Recover(ctx context.Context, sendAgain bool) (int, error) {
	const query = `
		UPDATE messages
		SET status = CASE WHEN $1 THEN 'pending' ELSE 'unknown' END,
			finished_at = CASE WHEN $1 THEN NULL ELSE now() END,
			reason = $2, attempts = attempts + 1, next_attempt_at = now(), lease_until = NULL
		WHERE status = 'sending' AND lease_until < now()
		RETURNING id, campaign_id, old.status`

	recovered, err := m.changeAndCancel(ctx, query, sendAgain, delivery.ReasonWorkerLost)
	if err != nil {
		return 0, fmt.Errorf("recover messages: %w", err)
	}
	return recovered, nil
}

// changedMessage also tells the status from before the change.
type changedMessage struct {
	ID         pgtype.UUID
	CampaignID pgtype.UUID
	Before     delivery.Status
}

// changeAndCancel runs an update that may set messages back to "pending". Those
// of a stopped campaign are closed in the same transaction, so nobody ever
// sees them waiting again.
func (m *Messages) changeAndCancel(ctx context.Context, update string, args ...any) (int, error) {
	changed := 0
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, update, args...)
		if err != nil {
			return err
		}
		messages, err := pgx.CollectRows(rows, pgx.RowToStructByPos[changedMessage])
		if err != nil {
			return err
		}
		changed = len(messages)
		ids := make([]pgtype.UUID, 0, len(messages))
		for _, message := range messages {
			ids = append(ids, message.ID)
			if message.Before != delivery.Unknown {
				continue // The campaign was still running.
			}
			if err := forgetFinalNumbers(ctx, tx, message.CampaignID); err != nil {
				return err
			}
		}
		_, err = cancelIfStopped(ctx, tx, ids)
		return err
	})
	return changed, err
}

// Backlog describes the waiting messages of every channel.
func (m *Messages) Backlog(ctx context.Context) (map[delivery.Channel]delivery.Backlog, error) {
	const query = `
		SELECT channel, sum(preparing), sum(set_aside), sum(due), sum(later), max(delay)
		FROM (
			SELECT channel, 0 AS preparing, 0 AS set_aside,
				count(*) FILTER (WHERE next_attempt_at <= now()) AS due,
				count(*) FILTER (WHERE next_attempt_at > now()) AS later,
				greatest(extract(epoch FROM now() - min(next_attempt_at)), 0)::float8 AS delay
			FROM messages WHERE status = 'pending'
			GROUP BY channel
			UNION ALL
			SELECT channel, CASE WHEN set_aside_at IS NULL THEN size ELSE 0 END, CASE WHEN set_aside_at IS NULL THEN 0 ELSE size END, 0, 0, 0
			FROM recipient_parts
		) waiting
		GROUP BY channel`

	backlogs := map[delivery.Channel]delivery.Backlog{}
	for _, channel := range delivery.Channels {
		backlogs[channel] = delivery.Backlog{}
	}
	rows, err := m.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read backlog: %w", err)
	}
	var channel delivery.Channel
	var unprepared, setAside, due, later int
	var delaySeconds float64
	_, err = pgx.ForEachRow(rows, []any{&channel, &unprepared, &setAside, &due, &later, &delaySeconds}, func() error {
		backlogs[channel] = delivery.Backlog{
			Preparing: unprepared, SetAside: setAside, Due: due, Later: later, Delay: time.Duration(delaySeconds * float64(time.Second)),
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read backlog: %w", err)
	}
	return backlogs, nil
}
