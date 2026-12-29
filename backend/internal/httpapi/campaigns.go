package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

type CampaignService interface {
	Create(ctx context.Context, origin campaign.Origin, draft campaign.Draft) (campaign.Campaign, error)
	Get(ctx context.Context, id string) (campaign.Campaign, error)
	List(ctx context.Context) ([]campaign.Summary, error)
	Update(ctx context.Context, id string, version int, draft campaign.Draft) (campaign.Campaign, error)
	Approve(ctx context.Context, id string, version int, gapsAccepted bool) (campaign.Campaign, error)
	Stop(ctx context.Context, id string) (campaign.Campaign, error)
}

type campaignHandler struct {
	service CampaignService
	logger  *slog.Logger
}

// draftRequest uses pointers to tell a missing rule, which would otherwise
// select everyone, from an empty one.
type draftRequest struct {
	Rule    *segment.Rule    `json:"rule"`
	Content *content.Content `json:"content"`
}

func (r draftRequest) draft() (campaign.Draft, error) {
	if r.Rule == nil || r.Content == nil {
		return campaign.Draft{}, errors.New("rule and content are required")
	}
	return campaign.Draft{Rule: *r.Rule, Content: *r.Content}, nil
}

type createCampaignRequest struct {
	campaign.Origin
	draftRequest
}

type updateCampaignRequest struct {
	Version int `json:"version"`
	draftRequest
}

type approveCampaignRequest struct {
	Version int `json:"version"`
	// GapsAccepted confirms that the marketer has seen the unsupported parts.
	GapsAccepted bool `json:"gaps_accepted"`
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
	created, err := h.service.Create(r.Context(), request.Origin, draft)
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
	// An object leaves room for paging later.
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
	updated, err := h.service.Update(r.Context(), r.PathValue("id"), request.Version, draft)
	h.respond(w, r, http.StatusOK, updated, err)
}

func (h campaignHandler) approve(w http.ResponseWriter, r *http.Request) {
	var request approveCampaignRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	approved, err := h.service.Approve(r.Context(), r.PathValue("id"), request.Version, request.GapsAccepted)
	h.respond(w, r, http.StatusOK, approved, err)
}

func (h campaignHandler) stop(w http.ResponseWriter, r *http.Request) {
	stopped, err := h.service.Stop(r.Context(), r.PathValue("id"))
	h.respond(w, r, http.StatusOK, stopped, err)
}

func (h campaignHandler) respond(w http.ResponseWriter, r *http.Request, status int, body campaign.Campaign, err error) {
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, status, body)
}
