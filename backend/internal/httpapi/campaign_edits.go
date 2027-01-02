package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/compose"
)

// CampaignEditor proposes changes without making them.
type CampaignEditor interface {
	Propose(ctx context.Context, id string, by account.UserID, request campaign.EditRequest, events campaign.EditEvents) ([]campaign.Proposal, error)
}

type editHandler struct {
	editor CampaignEditor
	logger *slog.Logger
}

// propose streams one "plan", any number of "progress" and then every
// "proposal", or ends with an "error".
func (h editHandler) propose(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), contentTimeout)
	defer cancel()

	var request campaign.EditRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if request.Version < 1 {
		writeInvalidJSON(w, errors.New("version is required"))
		return
	}
	stream := &eventStream{writer: w}
	proposals, err := h.editor.Propose(ctx, r.PathValue("id"), currentUser(r).ID, request, campaign.EditEvents{
		OnPlan:     func(plan compose.EditPlan) error { return stream.send("plan", plan) },
		OnProgress: func(progress compose.EditProgress) error { return stream.send("progress", progress) },
	})
	for _, proposal := range proposals {
		if err == nil {
			err = stream.send("proposal", proposal)
		}
	}
	if err == nil || r.Context().Err() != nil {
		return // Finished, or the person has closed the page.
	}
	stream.reportError(ctx, h.logger, err)
}

// acceptProposal takes no rule and no text: what is saved is what was shown.
func (h campaignHandler) acceptProposal(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ProposalID string `json:"proposal_id"`
		// RequestedAt may be null, but not missing, like for restore.
		RequestedAt json.RawMessage `json:"approval_requested_at"`
	}
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	known, err := readKnownRequest(request.RequestedAt)
	if err == nil && request.ProposalID == "" {
		err = errors.New("proposal_id is required")
	}
	if err != nil {
		writeInvalidJSON(w, err)
		return
	}
	accepted, err := h.service.AcceptProposal(r.Context(), r.PathValue("id"), currentUser(r).ID, request.ProposalID, known)
	h.respond(w, r, http.StatusOK, accepted, err)
}

// readKnownRequest makes callers say which request they have seen, so that they
// know that one ends.
func readKnownRequest(raw json.RawMessage) (campaign.KnownRequest, error) {
	var known campaign.KnownRequest
	if err := json.Unmarshal(raw, &known.At); err != nil {
		return known, errors.New("approval_requested_at is required, and null without a request")
	}
	return known, nil
}
