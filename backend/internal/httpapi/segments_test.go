package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

type fakeComposer struct{ err error }

func (f fakeComposer) Compose(context.Context, string) (compose.SegmentProposal, error) {
	return compose.SegmentProposal{
		Language:    "en",
		Rule:        segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"İstanbul"}}}},
		Unsupported: []segment.Gap{},
	}, f.err
}

type fakeCounter struct{ err error }

func (f fakeCounter) Count(_ context.Context, _ segment.Rule, mainLanguage string, chosen []string) (segment.Audience, error) {
	return segment.Audience{Total: 3, SMS: 2, Email: 1, Languages: []segment.LanguageAudience{
		{Language: "fr", TextLanguage: mainLanguage, Available: chosen == nil, Total: 3, SMS: 2, Email: 1},
	}}, f.err
}

func (f fakeCounter) Readings(_ context.Context, rule segment.Rule) ([]segment.Reading, error) {
	return []segment.Reading{{Rule: rule, Total: 5, Groups: []int{2, 3}}}, f.err
}

func post(composer SegmentComposer, counter AudienceCounter, path, body string) *httptest.ResponseRecorder {
	router := signedInRouter(Dependencies{Metrics: prometheus.NewRegistry(), Segments: composer, Audience: counter, Logger: slog.New(slog.DiscardHandler)})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return response
}

func TestComposeSegmentReturnsRuleAndAudience(t *testing.T) {
	response := post(fakeComposer{}, fakeCounter{}, "/segments/compose", `{"brief":"İstanbul"}`)

	want := `{"language":"en","rule":{"conditions":[{"cities":["İstanbul"],"type":"city"}]},"unsupported":[],"languages":["en","fr"],"audience":{"total":3,"sms":2,"email":1,"languages":[{"language":"fr","text_language":"en","available":true,"total":3,"sms":2,"email":1}]}}`
	if got := strings.TrimSpace(response.Body.String()); response.Code != http.StatusOK || got != want {
		t.Errorf("got %d %s, want 200 %s", response.Code, got, want)
	}
}

func TestReadingsAreListed(t *testing.T) {
	rule := `{"conditions":[],"any_of":[{"conditions":[{"cities":["Ankara"],"type":"city"}]},{"conditions":[{"cities":["İzmir"],"type":"city"}]}]}`
	response := post(fakeComposer{}, fakeCounter{}, "/segments/readings", `{"rule":`+rule+`}`)

	want := `{"readings":[{"rule":` + rule + `,"total":5,"groups":[2,3]}]}`
	if got := strings.TrimSpace(response.Body.String()); response.Code != http.StatusOK || got != want {
		t.Errorf("got %d %s, want 200 %s", response.Code, got, want)
	}
}

func TestEditSegmentKeepsTheGapsUnchecked(t *testing.T) {
	response := post(fakeComposer{}, fakeCounter{}, "/segments/edit",
		`{"rule":{"conditions":[]},"language":"en","unsupported":[{"quote":"kitap","reason":"unknown_value","replaced_by":3,"effect":"wider"}]}`)

	want := `{"language":"en","rule":{"conditions":[]},"unsupported":[{"quote":"kitap","reason":"unknown_value","replaced_by":null,"effect":"unchecked"}],"audience":{"total":3,"sms":2,"email":1,"languages":[{"language":"fr","text_language":"en","available":true,"total":3,"sms":2,"email":1}]}}`
	if got := strings.TrimSpace(response.Body.String()); response.Code != http.StatusOK || got != want {
		t.Errorf("got %d %s, want 200 %s", response.Code, got, want)
	}
}

func TestComposeSegmentReportsErrors(t *testing.T) {
	invalidRule := &validation.Error{Problems: []validation.Problem{{Path: "conditions[0]", Message: "bad"}}}

	tests := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{compose.ErrInvalidBrief, http.StatusUnprocessableEntity, "invalid_brief"},
		{fmt.Errorf("propose: %w", compose.ErrRefused), http.StatusUnprocessableEntity, "brief_refused"},
		{&compose.DeclinedError{Reason: "fraud"}, http.StatusUnprocessableEntity, "brief_refused"},
		{&compose.PersonalDataError{Kinds: []compose.PersonalDataKind{compose.PhoneNumber}}, http.StatusUnprocessableEntity, "personal_data"},
		{&compose.PersonalDataError{InOriginal: true}, http.StatusUnprocessableEntity, "personal_data_in_text"},
		{fmt.Errorf("%w: %w", compose.ErrUnusableAnswer, invalidRule), http.StatusBadGateway, "unusable_answer"},
		{fmt.Errorf("%w: %w", compose.ErrUnusableAnswer, compose.ErrInvalidLanguage), http.StatusBadGateway, "unusable_answer"},
		{compose.ErrInvalidLanguage, http.StatusUnprocessableEntity, "invalid_language"},
		{compose.ErrModelLimit, http.StatusTooManyRequests, "llm_limit_reached"},
		{compose.ErrModelUnavailable, http.StatusBadGateway, "llm_unavailable"},
		{errors.New("password=secret"), http.StatusInternalServerError, "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.wantCode, func(t *testing.T) {
			response := post(fakeComposer{err: tt.err}, fakeCounter{}, "/segments/compose", `{"brief":"x"}`)
			assertError(t, response, tt.wantStatus, tt.wantCode)
			if strings.Contains(response.Body.String(), "secret") {
				t.Error("internal error details reached the client")
			}
		})
	}
}

func TestCountAudienceReportsEveryProblem(t *testing.T) {
	counter := fakeCounter{err: &validation.Error{Problems: []validation.Problem{{Path: "conditions[0].days", Message: "bad"}}}}

	response := post(fakeComposer{}, counter, "/segments/audience", `{"rule":{"conditions":[]}}`)
	assertError(t, response, http.StatusUnprocessableEntity, "invalid_rule")
	if !strings.Contains(response.Body.String(), "conditions[0].days") {
		t.Errorf("problem path is missing from %s", response.Body)
	}
}

func TestSegmentEndpointsRejectMalformedBodies(t *testing.T) {
	tests := map[string]struct{ path, body string }{
		"not json":       {"/segments/compose", `brief`},
		"unknown field":  {"/segments/compose", `{"brief":"x","admin":true}`},
		"too large":      {"/segments/compose", `{"brief":"` + strings.Repeat("x", maxBodyBytes) + `"}`},
		"missing rule":   {"/segments/audience", `{}`},
		"no readings":    {"/segments/readings", `{}`},
		"missing gaps":   {"/segments/edit", `{"rule":{"conditions":[]}}`},
		"unknown filter": {"/segments/audience", `{"rule":{"conditions":[{"type":"raw_sql"}]}}`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			response := post(fakeComposer{}, fakeCounter{}, tt.path, tt.body)
			assertError(t, response, http.StatusBadRequest, "invalid_request")
		})
	}
}

func assertError(t *testing.T, response *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	var body apiError
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", response.Body, err)
	}
	if response.Code != wantStatus || body.Code != wantCode {
		t.Errorf("got %d %q, want %d %q", response.Code, body.Code, wantStatus, wantCode)
	}
}
