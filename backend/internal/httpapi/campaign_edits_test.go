package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/compose"
)

// fakeEditor reports a plan and a piece of text before it fails or finishes.
type fakeEditor struct {
	early, late error
	got         campaign.EditRequest
}

func (f *fakeEditor) Propose(_ context.Context, _ string, _ account.UserID, request campaign.EditRequest, events campaign.EditEvents) ([]campaign.Proposal, error) {
	f.got = request
	if f.early != nil {
		return nil, f.early
	}
	if err := events.OnPlan(compose.EditPlan{Alternatives: 2}); err != nil {
		return nil, err
	}
	piece := compose.EditProgress{Alternative: 2, Language: "tr", Variant: "a", ContentProgress: compose.ContentProgress{Field: "sms", Text: "Sel", Length: 3, Limit: 160}}
	if err := events.OnProgress(piece); err != nil {
		return nil, err
	}
	return []campaign.Proposal{{ID: new("p1"), Alternative: 1}, {Alternative: 2}}, f.late
}

func postEdit(editor CampaignEditor, body string) *httptest.ResponseRecorder {
	router := signedInRouter(Dependencies{Metrics: prometheus.NewRegistry(), Editor: editor, Logger: slog.New(slog.DiscardHandler)})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/campaigns/7/edits", strings.NewReader(body)))
	return response
}

func eventNames(response *httptest.ResponseRecorder) string {
	var names []string
	for line := range strings.Lines(response.Body.String()) {
		if name, ok := strings.CutPrefix(line, "event: "); ok {
			names = append(names, strings.TrimSpace(name))
		}
	}
	return strings.Join(names, " ")
}

func TestAnEditIsStreamed(t *testing.T) {
	editor := &fakeEditor{}
	response := postEdit(editor, `{"version":3,"instruction":"kısalt","scope":{"languages":["tr"]}}`)

	if got := eventNames(response); got != "plan progress proposal proposal" {
		t.Errorf("got the events %s", got)
	}
	for _, want := range []string{`{"alternative":2,"language":"tr","variant":"a","field":"sms","text":"Sel","length":3,"limit":160}`, `"proposal_id":"p1"`, `"proposal_id":null`} {
		if !strings.Contains(response.Body.String(), want) {
			t.Errorf("%s is missing in %s", want, response.Body)
		}
	}
	if editor.got.Version != 3 || editor.got.Instruction != "kısalt" || editor.got.Scope.Languages[0] != "tr" {
		t.Errorf("got the request %+v", editor.got)
	}
}

func TestAFailedEditHasNoProposal(t *testing.T) {
	response := postEdit(&fakeEditor{late: compose.ErrModelUnavailable}, `{"version":3}`)
	if got := eventNames(response); got != "plan progress error" {
		t.Errorf("got the events %s", got)
	}
}

func TestEditErrorsHaveTheirOwnCodes(t *testing.T) {
	tests := []struct {
		err       error
		status    int
		code      string
		inDetails string
	}{
		{&compose.InvalidScopeError{Fields: []string{"variants"}}, 422, "invalid_scope", `["variants"]`},
		{&compose.InstructionRefusedError{Reason: "fraud"}, 422, "instruction_refused", `["fraud"]`},
		{compose.ErrAlternativesNeedOneText, 422, "alternatives_need_one_text", ""},
		{campaign.ErrTooManyInstructions, 422, "too_many_instructions", ""},
		{campaign.ErrProposalNotFound, 404, "proposal_not_found", ""},
		{campaign.ErrVersionConflict, 409, "version_conflict", ""},
		{compose.ErrInvalidInstruction, 422, "invalid_instruction", ""},
	}
	for _, test := range tests {
		response := postEdit(&fakeEditor{early: test.err}, `{"version":3}`)
		assertError(t, response, test.status, test.code)
		if !strings.Contains(response.Body.String(), test.inDetails) {
			t.Errorf("%s: got %s", test.code, response.Body)
		}
	}
	assertError(t, postEdit(&fakeEditor{}, `{"instruction":"x"}`), http.StatusBadRequest, "invalid_request")
	assertError(t, postEdit(&fakeEditor{}, `{"version":3,"rule":{}}`), http.StatusBadRequest, "invalid_request")
}

func TestAcceptingTakesOnlyAProposal(t *testing.T) {
	accept := func(body string) *httptest.ResponseRecorder {
		return requestCampaign(fakeCampaigns{}, http.MethodPost, "/campaigns/7/edits/accept", body)
	}
	for body, want := range map[string]string{
		`{"proposal_id":"p","approval_requested_at":null}`:                   "p, known false",
		`{"proposal_id":"p","approval_requested_at":"2027-01-02T10:00:00Z"}`: "p, known true",
	} {
		if response := accept(body); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), want) {
			t.Errorf("%s: got %d %s", body, response.Code, response.Body)
		}
	}
	for _, body := range []string{
		`{"proposal_id":"p"}`, `{"approval_requested_at":null}`, `{"proposal_id":"p","approval_requested_at":"soon"}`,
		`{"proposal_id":"p","approval_requested_at":null,"rule":{"conditions":[]}}`,
	} {
		assertError(t, accept(body), http.StatusBadRequest, "invalid_request")
	}
}
