package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"

	"smart-campaign-composer/internal/campaign"
)

type historyResponse struct {
	Events     []campaign.Event `json:"events"`
	NextCursor *string          `json:"next_cursor"`
}

func (h campaignHandler) history(w http.ResponseWriter, r *http.Request) {
	request, err := readHistoryRequest(r.URL.Query())
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	history, err := h.service.History(r.Context(), r.PathValue("id"), request)
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	response := historyResponse{Events: history.Events}
	if history.Before != 0 {
		response.NextCursor = new(base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(history.Before))))
	}
	writeJSON(w, http.StatusOK, response)
}

// readHistoryRequest treats an empty parameter like a missing one.
func readHistoryRequest(query url.Values) (campaign.HistoryRequest, error) {
	var request campaign.HistoryRequest
	var invalid []string
	switch query.Get("grouped") {
	case "", "true":
	case "false":
		request.EverySave = true
	default:
		invalid = append(invalid, "grouped")
	}
	if cursor := query.Get("cursor"); cursor != "" {
		decoded, decodeErr := base64.RawURLEncoding.DecodeString(cursor)
		before, err := strconv.Atoi(string(decoded))
		if decodeErr != nil || err != nil || before < 1 || before > math.MaxInt32 {
			invalid = append(invalid, "cursor")
		}
		request.Before = before
	}
	if len(invalid) > 0 {
		return campaign.HistoryRequest{}, &invalidFilterError{Parameters: invalid}
	}
	return request, nil
}

func (h campaignHandler) revision(w http.ResponseWriter, r *http.Request) {
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || version < 1 || version > math.MaxInt32 {
		writeError(r.Context(), w, h.logger, campaign.ErrRevisionNotFound)
		return
	}
	revision, err := h.service.Revision(r.Context(), r.PathValue("id"), version)
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, revision)
}

func (h campaignHandler) restore(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Version     int `json:"version"`
		FromVersion int `json:"from_version"`
		// RequestedAt may be null, but not missing: the caller must know that a
		// request ends.
		RequestedAt json.RawMessage `json:"approval_requested_at"`
	}
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if request.Version < 1 || request.FromVersion < 1 || request.FromVersion > math.MaxInt32 {
		writeInvalidJSON(w, errors.New("version and from_version are required"))
		return
	}
	restoration := campaign.Restoration{Version: request.Version, From: request.FromVersion}
	if err := json.Unmarshal(request.RequestedAt, &restoration.Request.At); err != nil {
		writeInvalidJSON(w, errors.New("approval_requested_at is required, and null without a request"))
		return
	}
	restored, err := h.service.Restore(r.Context(), r.PathValue("id"), currentUser(r).ID, restoration)
	h.respond(w, r, http.StatusOK, restored, err)
}
