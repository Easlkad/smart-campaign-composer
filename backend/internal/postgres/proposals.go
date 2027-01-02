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

// keepProposals is long enough to read a proposal and decide.
const keepProposals = time.Hour

// SaveProposals also removes what nobody can accept anymore.
func (c *Campaigns) SaveProposals(ctx context.Context, campaignID string, by account.UserID, proposals []campaign.StoredProposal) ([]string, error) {
	parsed, err := parseID(campaignID)
	if err != nil {
		return nil, err
	}
	const save = `
		INSERT INTO campaign_proposals (campaign_id, version, draft, instructed, created_by)
		VALUES ($1, $2, $3, $4, $5) RETURNING id::text`

	ids := make([]string, len(proposals))
	batch := &pgx.Batch{} // Postgres runs it as one transaction.
	batch.Queue(`DELETE FROM campaign_proposals WHERE created_at < now() - $1::interval`, keepProposals)
	for i, proposal := range proposals {
		batch.Queue(save, parsed, proposal.Version, proposal.After, proposal.Instructed, by).QueryRow(func(row pgx.Row) error { return row.Scan(&ids[i]) })
	}
	if err := c.pool.SendBatch(ctx, batch).Close(); err != nil {
		return nil, fmt.Errorf("save proposals: %w", err)
	}
	return ids, nil
}

func (c *Campaigns) Proposal(ctx context.Context, campaignID, proposalID string) (campaign.StoredProposal, error) {
	parsed, err := parseID(campaignID)
	if err != nil {
		return campaign.StoredProposal{}, err
	}
	var id pgtype.UUID
	if id.Scan(proposalID) != nil {
		return campaign.StoredProposal{}, campaign.ErrProposalNotFound
	}
	const query = `
		SELECT version, draft, instructed FROM campaign_proposals
		WHERE id = $1 AND campaign_id = $2 AND created_at >= now() - $3::interval`

	var found campaign.StoredProposal
	err = c.pool.QueryRow(ctx, query, id, parsed, keepProposals).Scan(&found.Version, &found.After, &found.Instructed)
	if errors.Is(err, pgx.ErrNoRows) {
		return campaign.StoredProposal{}, campaign.ErrProposalNotFound
	}
	if err != nil {
		return campaign.StoredProposal{}, fmt.Errorf("read proposal: %w", err)
	}
	return found, nil
}
