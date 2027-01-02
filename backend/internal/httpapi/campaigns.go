package httpapi

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

type CampaignService interface {
	CampaignDecliner
	Create(ctx context.Context, by account.UserID, origin campaign.Origin, draft campaign.Draft) (campaign.Campaign, error)
	Get(ctx context.Context, id string) (campaign.Campaign, error)
	List(ctx context.Context) ([]campaign.Summary, error)
	Search(ctx context.Context, search campaign.Search) (campaign.Page, error)
	Creators(ctx context.Context) ([]campaign.Person, error)
	Update(ctx context.Context, id string, by account.UserID, version int, known campaign.KnownRequest, draft campaign.Draft) (campaign.Campaign, error)
	Restore(ctx context.Context, id string, by account.UserID, restoration campaign.Restoration) (campaign.Campaign, error)
	AcceptProposal(ctx context.Context, id string, by account.UserID, proposalID string, known campaign.KnownRequest) (campaign.Campaign, error)
	History(ctx context.Context, id string, request campaign.HistoryRequest) (campaign.History, error)
	Revision(ctx context.Context, id string, version int) (campaign.Revision, error)
	RequestApproval(ctx context.Context, id string, by account.UserID, version int) (campaign.Campaign, error)
	Approve(ctx context.Context, id string, by account.User, approval campaign.Approval) (campaign.Campaign, error)
	Stop(ctx context.Context, id string, by account.UserID) (campaign.Campaign, error)
	CountVariants(ctx context.Context, id string) (campaign.VariantCounts, error)
}

type campaignHandler struct {
	service CampaignService
	logger  *slog.Logger
}

// draftRequest uses pointers to tell a missing rule, which would otherwise
// select everyone, from an empty one.
type draftRequest struct {
	Rule  *segment.Rule   `json:"rule"`
	Texts []campaign.Text `json:"texts"`
	// AngleB is empty or missing without an A/B test.
	AngleB content.Angle `json:"angle_b"`
	// Languages may be missing. A new campaign then gets all that are offered,
	// and a saved one keeps its own.
	Languages []string `json:"languages"`
	// Instructions may be missing, which keeps them. Others can only be removed.
	Instructions []compose.Instruction `json:"instructions"`
}

func (r draftRequest) draft() (campaign.Draft, error) {
	if r.Rule == nil || len(r.Texts) == 0 {
		return campaign.Draft{}, errors.New("rule and texts are required")
	}
	for i, text := range r.Texts {
		// Without an A/B test nobody has to know about variants.
		r.Texts[i].Variant = cmp.Or(text.Variant, content.A)
	}
	return campaign.Draft{Rule: *r.Rule, Texts: r.Texts, AngleB: r.AngleB, Languages: r.Languages, Instructions: r.Instructions}, nil
}

type createCampaignRequest struct {
	campaign.Origin
	draftRequest
}

type updateCampaignRequest struct {
	Version int `json:"version"`
	// RequestedAt is the request for approval that the person has seen. Without
	// it no request may end.
	RequestedAt *time.Time `json:"approval_requested_at"`
	draftRequest
}

func (h campaignHandler) create(w http.ResponseWriter, r *http.Request) {
	var request createCampaignRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	draft, err := request.draft()
	if err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if request.Unsupported == nil {
		// The person who approves would not learn what the rule is missing.
		writeInvalidJSON(w, errors.New("unsupported is required"))
		return
	}
	created, err := h.service.Create(r.Context(), currentUser(r).ID, request.Origin, draft)
	h.respond(w, r, http.StatusCreated, created, err)
}

func (h campaignHandler) get(w http.ResponseWriter, r *http.Request) {
	found, err := h.service.Get(r.Context(), r.PathValue("id"))
	h.respond(w, r, http.StatusOK, found, err)
}

func (h campaignHandler) list(w http.ResponseWriter, r *http.Request) {
	campaigns, err := h.service.List(r.Context())
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]campaign.Summary{"campaigns": campaigns})
}

func (h campaignHandler) update(w http.ResponseWriter, r *http.Request) {
	var request updateCampaignRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	draft, err := request.draft()
	if err != nil {
		writeInvalidJSON(w, err)
		return
	}
	updated, err := h.service.Update(r.Context(), r.PathValue("id"), currentUser(r).ID, request.Version, campaign.KnownRequest{At: request.RequestedAt}, draft)
	h.respond(w, r, http.StatusOK, updated, err)
}

func (h campaignHandler) requestApproval(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Version int `json:"version"`
	}
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	requested, err := h.service.RequestApproval(r.Context(), r.PathValue("id"), currentUser(r).ID, request.Version)
	h.respond(w, r, http.StatusOK, requested, err)
}

func (h campaignHandler) approve(w http.ResponseWriter, r *http.Request) {
	var approval campaign.Approval
	if err := readJSON(w, r, &approval); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	approved, err := h.service.Approve(r.Context(), r.PathValue("id"), currentUser(r), approval)
	h.respond(w, r, http.StatusOK, approved, err)
}

func (h campaignHandler) stop(w http.ResponseWriter, r *http.Request) {
	stopped, err := h.service.Stop(r.Context(), r.PathValue("id"), currentUser(r).ID)
	h.respond(w, r, http.StatusOK, stopped, err)
}

func (h campaignHandler) countVariants(w http.ResponseWriter, r *http.Request) {
	counts, err := h.service.CountVariants(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, counts)
}

func (h campaignHandler) respond(w http.ResponseWriter, r *http.Request, status int, body campaign.Campaign, err error) {
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, status, body)
}
