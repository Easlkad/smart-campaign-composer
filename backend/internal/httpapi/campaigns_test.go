package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/validation"
)

// fakeCampaigns answers every call with the ID and version it was given.
type fakeCampaigns struct{ err error }

func (f fakeCampaigns) Create(_ context.Context, by account.UserID, origin campaign.Origin, draft campaign.Draft) (campaign.Campaign, error) {
	return campaign.Campaign{ID: "new", CreatedBy: &campaign.Person{Username: string(by)}, Origin: origin, Draft: draft, Version: 1}, f.err
}

func (f fakeCampaigns) Get(_ context.Context, id string) (campaign.Campaign, error) {
	return campaign.Campaign{ID: id, Version: 1}, f.err
}

func (f fakeCampaigns) List(context.Context) ([]campaign.Summary, error) {
	return []campaign.Summary{{ID: "7", Messages: 3, Waiting: 1, Sent: 2}}, f.err
}

func (f fakeCampaigns) Search(_ context.Context, search campaign.Search) (campaign.Page, error) {
	// The brief tells what was asked for.
	return campaign.Page{
		Campaigns: []campaign.Summary{{ID: "7", Brief: fmt.Sprintf("%+v", search)}}, Total: 1000, TotalIsMinimum: true,
		Next: &campaign.Cursor{CampaignID: "00000000-0000-7000-8000-000000000007"},
	}, f.err
}

func (f fakeCampaigns) Creators(context.Context) ([]campaign.Person, error) {
	return []campaign.Person{{Username: "ada", Name: "Ada"}}, f.err
}

func (f fakeCampaigns) Update(_ context.Context, id string, _ account.UserID, version int, known campaign.KnownRequest, draft campaign.Draft) (campaign.Campaign, error) {
	if version == 1 && known.At == nil {
		return campaign.Campaign{}, campaign.ErrRequestChanged
	}
	return campaign.Campaign{ID: id, Draft: draft, Version: version + 1}, f.err
}

func (f fakeCampaigns) RequestApproval(_ context.Context, id string, by account.UserID, version int) (campaign.Campaign, error) {
	request := campaign.ApprovalRequest{RequestedAt: new(time.Unix(0, 0).UTC()), RequestedBy: &campaign.Person{Username: string(by)}}
	return campaign.Campaign{ID: id, Version: version, ApprovalRequest: request}, f.err
}

func (f fakeCampaigns) Approve(_ context.Context, id string, by account.User, approval campaign.Approval) (campaign.Campaign, error) {
	return campaign.Campaign{
		ID: id, ApprovedBy: &campaign.Person{Username: string(by.ID)}, Version: approval.Version, GapsAccepted: approval.GapsAccepted, ScheduledAt: approval.ScheduledAt,
	}, f.err
}

func (f fakeCampaigns) Restore(_ context.Context, id string, by account.UserID, restoration campaign.Restoration) (campaign.Campaign, error) {
	if restoration.Version == 1 {
		return campaign.Campaign{}, campaign.ErrRequestChanged
	}
	brief := fmt.Sprintf("from %d, no request", restoration.From)
	if at := restoration.Request.At; at != nil {
		brief = fmt.Sprintf("from %d, request %d", restoration.From, at.Nanosecond())
	}
	return campaign.Campaign{ID: id, CreatedBy: &campaign.Person{Username: string(by)}, Version: restoration.Version + 1, Origin: campaign.Origin{Brief: brief}}, f.err
}

func (f fakeCampaigns) AcceptProposal(_ context.Context, id string, by account.UserID, proposalID string, known campaign.KnownRequest) (campaign.Campaign, error) {
	brief := fmt.Sprintf("%s, known %t", proposalID, known.At != nil)
	return campaign.Campaign{ID: id, CreatedBy: &campaign.Person{Username: string(by)}, Origin: campaign.Origin{Brief: brief}}, f.err
}

func (f fakeCampaigns) History(_ context.Context, _ string, request campaign.HistoryRequest) (campaign.History, error) {
	return campaign.History{Events: []campaign.Event{{Number: request.Before, Kind: campaign.EventKind(fmt.Sprint(request.EverySave))}}, Before: 16}, f.err
}

func (f fakeCampaigns) Revision(_ context.Context, _ string, version int) (campaign.Revision, error) {
	return campaign.Revision{Version: version}, f.err
}

func (fakeCampaigns) Decline(context.Context, string, account.UserID, compose.DeclineReason) error {
	return nil
}

func (f fakeCampaigns) Stop(_ context.Context, id string, by account.UserID) (campaign.Campaign, error) {
	return campaign.Campaign{ID: id, StoppedBy: &campaign.Person{Username: string(by)}, StoppedAt: new(time.Unix(0, 0).UTC())}, f.err
}

func (f fakeCampaigns) CountVariants(context.Context, string) (campaign.VariantCounts, error) {
	return campaign.VariantCounts{A: campaign.VariantCount{People: 2, SMS: 1, Email: 2}}, f.err
}

func requestCampaign(service CampaignService, method, path, body string) *httptest.ResponseRecorder {
	router := signedInRouter(Dependencies{Metrics: prometheus.NewRegistry(), Campaigns: service, Logger: slog.New(slog.DiscardHandler)})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
	return response
}

func TestCampaignEndpoints(t *testing.T) {
	const draft = `"rule":{"conditions":[]},"texts":[{"language":"tr","sms":"Selam","email_subject":"","email_body":""}]`

	tests := []struct {
		method, path, body string
		wantStatus         int
		wantInBody         string
	}{
		{"POST", "/campaigns", `{"brief":"x","unsupported":[],` + draft + `}`, http.StatusCreated, `"texts":[{"language":"tr","variant":"a","sms":"Selam"`},
		{"PUT", "/campaigns/7", `{"version":2,"angle_b":"urgency",` + draft + `}`, http.StatusOK, `"angle_b":"urgency"`},
		{"GET", "/campaigns/7/variants", ``, http.StatusOK, `{"a":{"people":2,"sms":1,"email":2},"b":{"people":0,"sms":0,"email":0}}`},
		{"GET", "/campaigns", ``, http.StatusOK, `{"campaigns":[{"id":"7",`},
		{"GET", "/campaigns/7/history", ``, http.StatusOK, `{"events":[{"number":0,"group_start":0,"kind":"false"`},
		{"GET", "/campaigns/7/history?grouped=false&cursor=MTY", ``, http.StatusOK, `{"events":[{"number":16,"group_start":0,"kind":"true"`},
		{"GET", "/campaigns/7/history?grouped=true&cursor=", ``, http.StatusOK, `"next_cursor":"MTY"`},
		{"GET", "/campaigns/7/history?grouped=x&cursor=LTE", ``, http.StatusBadRequest, `"details":["grouped","cursor"]`},
		{"GET", "/campaigns/7/history?cursor=!", ``, http.StatusBadRequest, `"details":["cursor"]`},
		{"GET", "/campaigns/7/history?cursor=OTk5OTk5OTk5OTk5", ``, http.StatusBadRequest, `"details":["cursor"]`},
		{"GET", "/campaigns/7/revisions/5", ``, http.StatusOK, `{"version":5,`},
		{"GET", "/campaigns/7/revisions/x", ``, http.StatusNotFound, "revision_not_found"},
		{"GET", "/campaigns/7/revisions/99999999999", ``, http.StatusNotFound, "revision_not_found"},
		{"POST", "/campaigns/7/restore", `{"version":15,"from_version":5,"approval_requested_at":null}`, http.StatusOK, `"brief":"from 5, no request"`},
		{"POST", "/campaigns/7/restore", `{"version":15,"from_version":5,"approval_requested_at":"2027-01-02T10:00:00.123456Z"}`, http.StatusOK, `"brief":"from 5, request 123456000"`},
		{"POST", "/campaigns/7/restore", `{"version":15,"from_version":5,"approval_requested_at":null}`, http.StatusOK, `"version":16`},
		{"POST", "/campaigns/7/restore", `{"version":15,"from_version":5}`, http.StatusBadRequest, "approval_requested_at is required"},
		{"POST", "/campaigns/7/restore", `{"version":15,"from_version":5,"approval_requested_at":"now"}`, http.StatusBadRequest, "invalid_request"},
		{"POST", "/campaigns/7/restore", `{"version":1,"from_version":5,"approval_requested_at":null}`, http.StatusConflict, "approval_request_changed"},
		{"POST", "/campaigns/7/restore", `{"version":15}`, http.StatusBadRequest, "invalid_request"},
		{"GET", "/campaigns/creators", ``, http.StatusOK, `{"creators":[{"username":"ada","name":"Ada"}]}`},
		{"GET", "/campaigns/7", ``, http.StatusOK, `"id":"7"`},
		{"PUT", "/campaigns/7", `{"version":2,` + draft + `}`, http.StatusOK, `"version":3`},
		{"PUT", "/campaigns/7", `{"version":2,"languages":["tr","fr"],` + draft + `}`, http.StatusOK, `"languages":["tr","fr"]`},
		{"POST", "/campaigns", `{"brief":"x","unsupported":[],"languages":["tr"],` + draft + `}`, http.StatusCreated, `"languages":["tr"]`},
		{"PUT", "/campaigns/7", `{"version":1,` + draft + `}`, http.StatusConflict, "approval_request_changed"},
		{"PUT", "/campaigns/7", `{"version":1,"approval_requested_at":"2027-01-02T10:00:00.123456Z",` + draft + `}`, http.StatusOK, `"version":2`},
		{"POST", "/campaigns/7/approve", `{"version":2}`, http.StatusOK, `"gaps_accepted":false`},
		{"POST", "/campaigns/7/approve", `{"version":2,"gaps_accepted":true}`, http.StatusOK, `"gaps_accepted":true`},
		{"POST", "/campaigns/7/approve", `{"version":2,"scheduled_at":"2027-01-02T10:00:00+03:00"}`, http.StatusOK, `"scheduled_at":"2027-01-02T10:00:00+03:00"`},
		{"POST", "/campaigns/7/approve", `{"version":2,"scheduled_at":"2027-01-02T10:00"}`, http.StatusBadRequest, "invalid_request"},
		{"POST", "/campaigns/7/stop", ``, http.StatusOK, `"stopped_at":"1970-01-01T00:00:00Z"`},
		{"POST", "/campaigns", `{"brief":"x",` + draft + `}`, http.StatusBadRequest, "unsupported is required"},
		{"POST", "/campaigns", `{"brief":"x","unsupported":[],"rule":{"conditions":[]},"texts":[]}`, http.StatusBadRequest, "rule and texts are required"},
		{"POST", "/campaigns", `{"brief":"x"}`, http.StatusBadRequest, "invalid_request"},
		{"PUT", "/campaigns/7", `{"version":2}`, http.StatusBadRequest, "invalid_request"},
	}
	for _, tt := range tests {
		response := requestCampaign(fakeCampaigns{}, tt.method, tt.path, tt.body)
		if response.Code != tt.wantStatus || !strings.Contains(response.Body.String(), tt.wantInBody) {
			t.Errorf("%s %s %s: got %d %s", tt.method, tt.path, tt.body, response.Code, response.Body)
		}
	}
}

func TestCampaignErrors(t *testing.T) {
	invalidContent := &validation.Error{Problems: []validation.Problem{{Path: "sms", Message: "too long"}}}

	tests := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{campaign.ErrNotFound, http.StatusNotFound, "campaign_not_found"},
		{campaign.ErrVersionConflict, http.StatusConflict, "version_conflict"},
		{campaign.ErrAlreadyApproved, http.StatusConflict, "already_approved"},
		{campaign.ErrOtherSchedule, http.StatusConflict, "other_schedule"},
		{campaign.ErrInvalidSchedule, http.StatusUnprocessableEntity, "invalid_schedule"},
		{campaign.ErrGapsNotAccepted, http.StatusUnprocessableEntity, "gaps_not_accepted"},
		{campaign.ErrEveryoneNotAccepted, http.StatusUnprocessableEntity, "everyone_not_accepted"},
		{&campaign.MissingTextsError{Languages: []string{"en"}}, http.StatusUnprocessableEntity, "missing_texts"},
		{&campaign.OutdatedTextsError{Texts: []string{"tr.a"}}, http.StatusUnprocessableEntity, "outdated_texts"},
		{&campaign.MissingVariantError{Languages: []string{"en"}}, http.StatusUnprocessableEntity, "missing_variant"},
		{campaign.ErrUnclearSegment, http.StatusUnprocessableEntity, "unclear_segment"},
		{fmt.Errorf("approve: %w", campaign.ErrNoRecipients), http.StatusUnprocessableEntity, "no_recipients"},
		{fmt.Errorf("%w: %w", campaign.ErrInvalidContent, invalidContent), http.StatusUnprocessableEntity, "invalid_content"},
	}
	for _, tt := range tests {
		t.Run(tt.wantCode, func(t *testing.T) {
			response := requestCampaign(fakeCampaigns{err: tt.err}, "POST", "/campaigns/7/approve", `{"version":1}`)
			assertError(t, response, tt.wantStatus, tt.wantCode)
		})
	}
}
