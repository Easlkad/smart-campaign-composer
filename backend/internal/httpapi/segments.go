package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/segment"
)

// segmentTimeout covers a model answer and one correction.
const segmentTimeout = 90 * time.Second

type SegmentComposer interface {
	Compose(ctx context.Context, brief string) (compose.SegmentProposal, error)
}

type AudienceCounter interface {
	Count(ctx context.Context, rule segment.Rule, mainLanguage string, chosen []string) (segment.Audience, error)
	Readings(ctx context.Context, rule segment.Rule) ([]segment.Reading, error)
}

type segmentHandler struct {
	composer   SegmentComposer
	audience   AudienceCounter
	vocabulary compose.VocabularySource
	logger     *slog.Logger
}

type composeSegmentRequest struct {
	Brief string `json:"brief"`
}

type segmentResponse struct {
	compose.SegmentProposal
	// Languages is a suggestion for a new campaign, and missing after an edit.
	Languages []string         `json:"languages,omitempty"`
	Audience  segment.Audience `json:"audience"`
}

type editSegmentRequest struct {
	Rule     *segment.Rule `json:"rule"`
	Language string        `json:"language"`
	// Languages are missing when nobody has chosen them yet.
	Languages []string `json:"languages"`
	// Unsupported are the gaps of the rule before the edit.
	Unsupported []segment.Gap `json:"unsupported"`
}

type readingsRequest struct {
	Rule *segment.Rule `json:"rule"`
}

type readingsResponse struct {
	Readings []segment.Reading `json:"readings"`
}

type countAudienceRequest struct {
	Rule      *segment.Rule `json:"rule"`
	Language  string        `json:"language"`
	Languages []string      `json:"languages"`
}

func (h segmentHandler) compose(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), segmentTimeout)
	defer cancel()

	var request composeSegmentRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	proposal, err := h.composer.Compose(ctx, request.Brief)
	if err != nil {
		writeError(ctx, w, h.logger, err)
		return
	}
	audience, err := h.audience.Count(ctx, proposal.Rule, proposal.Language, nil)
	if err != nil {
		writeError(ctx, w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, segmentResponse{
		SegmentProposal: proposal, Languages: audience.SuggestLanguages(proposal.Language), Audience: audience,
	})
}

// edit answers like compose, for a rule that the marketer has edited.
func (h segmentHandler) edit(w http.ResponseWriter, r *http.Request) {
	var request editSegmentRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if request.Rule == nil || request.Unsupported == nil {
		writeInvalidJSON(w, errors.New("rule and unsupported are required"))
		return
	}
	audience, err := h.audience.Count(r.Context(), *request.Rule, request.Language, request.Languages)
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	edited := compose.SegmentProposal{
		Language: request.Language, Rule: *request.Rule, Unsupported: segment.UncheckGaps(request.Unsupported),
	}
	writeJSON(w, http.StatusOK, segmentResponse{SegmentProposal: edited, Audience: audience})
}

func (h segmentHandler) listVocabulary(w http.ResponseWriter, r *http.Request) {
	vocabulary, err := h.vocabulary.Vocabulary(r.Context())
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, vocabulary)
}

// countAudience serves the rules of saved campaigns.
func (h segmentHandler) countAudience(w http.ResponseWriter, r *http.Request) {
	var request countAudienceRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if request.Rule == nil {
		writeInvalidJSON(w, errors.New("rule is required"))
		return
	}
	audience, err := h.audience.Count(r.Context(), *request.Rule, request.Language, request.Languages)
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, audience)
}

// listReadings helps the marketer to check the "or" of a rule.
func (h segmentHandler) listReadings(w http.ResponseWriter, r *http.Request) {
	var request readingsRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	if request.Rule == nil {
		writeInvalidJSON(w, errors.New("rule is required"))
		return
	}
	readings, err := h.audience.Readings(r.Context(), *request.Rule)
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, readingsResponse{Readings: readings})
}
