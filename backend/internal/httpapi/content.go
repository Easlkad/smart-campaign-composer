package httpapi

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

const contentTimeout = 90 * time.Second

type ContentComposer interface {
	Compose(ctx context.Context, task compose.Task, onProgress func(compose.ContentProgress) error) (compose.ContentDraft, error)
	Check(ctx context.Context, task compose.Task, edited content.Content) (compose.ContentDraft, error)
}

// CampaignDecliner remembers that the model has refused a saved campaign.
type CampaignDecliner interface {
	Decline(ctx context.Context, id string, by account.UserID, reason compose.DeclineReason) error
}

type contentHandler struct {
	composer  ContentComposer
	campaigns CampaignDecliner
	logger    *slog.Logger
}

type composeContentRequest struct {
	Brief string        `json:"brief"`
	Rule  *segment.Rule `json:"rule"`
	// Language is the one of this text, MainLanguage the one of the brief.
	Language     string `json:"language"`
	MainLanguage string `json:"main_language"`
	// Languages are all of the campaign, or missing when nobody has chosen.
	Languages []string `json:"languages"`
	// Alternative asks for text B of an A/B test.
	Alternative *compose.Alternative `json:"alternative"`
	// Variant is a when it is missing. It selects the instructions.
	Variant      content.Variant       `json:"variant"`
	Instructions []compose.Instruction `json:"instructions"`
	// CampaignID is empty as long as the campaign has not been saved.
	CampaignID string `json:"campaign_id"`
}

func (r composeContentRequest) task() (compose.Task, error) {
	if r.Rule == nil {
		return compose.Task{}, errors.New("rule is required")
	}
	return compose.Task{
		Brief: r.Brief, Rule: *r.Rule,
		Readers:     content.Readers{Language: r.Language, MainLanguage: r.MainLanguage, Languages: r.Languages},
		Alternative: r.Alternative, Variant: cmp.Or(r.Variant, content.A), Instructions: r.Instructions,
	}, nil
}

type checkContentRequest struct {
	composeContentRequest
	Content *content.Content `json:"content"`
	// WrittenFor is missing when the text was written for the rule.
	WrittenFor *segment.Rule `json:"written_for"`
}

// compose streams any number of "progress" events, followed by one "draft"
// or "error" event. The draft replaces everything that was streamed.
func (h contentHandler) compose(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), contentTimeout)
	defer cancel()

	var request composeContentRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	task, err := request.task()
	if err != nil {
		writeInvalidJSON(w, err)
		return
	}

	stream := &eventStream{writer: w}
	draft, err := h.composer.Compose(ctx, task, func(progress compose.ContentProgress) error {
		return stream.send("progress", progress)
	})
	if err == nil {
		err = stream.send("draft", draft)
	} else {
		err = h.recordDecline(ctx, request.CampaignID, currentUser(r).ID, err)
	}
	if err == nil || r.Context().Err() != nil {
		return // Finished, or the marketer has closed the page.
	}
	h.reportError(ctx, stream, err)
}

// recordDecline returns the error to report. The refusal counts even when the
// marketer has closed the page in the meantime.
func (h contentHandler) recordDecline(ctx context.Context, campaignID string, by account.UserID, err error) error {
	var declined *compose.DeclinedError
	if campaignID == "" || !errors.As(err, &declined) {
		return err
	}
	if failure := h.campaigns.Decline(context.WithoutCancel(ctx), campaignID, by, declined.Reason); failure != nil {
		return failure
	}
	return err
}

// check serves texts that the marketer is editing. A text with problems is a
// normal answer here, not an error.
func (h contentHandler) check(w http.ResponseWriter, r *http.Request) {
	var request checkContentRequest
	if err := readJSON(w, r, &request); err != nil {
		writeInvalidJSON(w, err)
		return
	}
	task, err := request.task()
	if err == nil && request.Content == nil {
		err = errors.New("content is required")
	}
	if err != nil {
		writeInvalidJSON(w, err)
		return
	}
	task.WrittenFor = request.WrittenFor
	draft, err := h.composer.Check(r.Context(), task, *request.Content)
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

func (h contentHandler) reportError(ctx context.Context, stream *eventStream, err error) {
	if !stream.started {
		writeError(ctx, stream.writer, h.logger, err)
		return
	}
	status, body := describeError(err)
	logFailure(ctx, h.logger, status, body, err)
	// A failed write means that nobody is listening anymore.
	_ = stream.send("error", body)
}
