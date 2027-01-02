package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/report"
)

// fakeReports repeats what it was asked for.
type fakeReports struct{ err error }

func (f fakeReports) Current(context.Context) (report.Current, error) {
	none := report.Group{Campaigns: []report.Line{}}
	waiting := report.Group{Total: 63, Campaigns: []report.Line{{ID: "7", State: campaign.StateRequested, RequestedAt: new(time.Unix(0, 0).UTC())}}}
	return report.Current{Sending: none, Awaiting: waiting, Scheduled: none}, f.err
}

func (f fakeReports) Summary(_ context.Context, period report.Period) (report.Summary, error) {
	return report.Summarize(period, nil, report.Campaigns{}, report.Freshness{}), f.err
}

func (f fakeReports) Campaigns(_ context.Context, period report.Period, cursor *campaign.Cursor) (report.Page, error) {
	return report.Page{Campaigns: []report.CampaignOutcomes{{ID: "7", LastDay: period.To.Format(time.DateOnly)}}, Next: cursor}, f.err
}

func requestReport(reader ReportReader, path string) *httptest.ResponseRecorder {
	router := signedInRouter(Dependencies{Metrics: prometheus.NewRegistry(), Reports: reader, Logger: slog.New(slog.DiscardHandler)})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	return response
}

func TestReports(t *testing.T) {
	cursor := *encodeCursor(&campaign.Cursor{CampaignID: "0198c1f2-0000-7000-8000-00000000abcd"})
	for path, want := range map[string]string{
		"/reports/now": `"sending":{"total":0,"campaigns":[]},"awaiting":{"total":63,"campaigns":[{"id":"7","brief":"","state":"requested","approval_requested_at":"1970-01-01T00:00:00Z"}]}`,
		"/reports/summary?from=2026-12-31&to=2026-12-31":                          `"days":[{"day":"2026-12-31","sms":0,"email":0}],"reasons":[]`,
		"/reports/summary?from=2026-01-01&to=2027-01-01":                          `"uncounted_campaigns":0,"totals":{"campaigns":0,"sms":{"sent":0,"cancelled":0,"failed":0,"skipped":0,"unknown":0}`,
		"/reports/campaigns?from=2026-12-30&to=2026-12-31&cursor=" + cursor:       `"last_day":"2026-12-31","sms":{"sent":0`,
		"/reports/campaigns?from=2026-12-30&to=2026-12-31&cursor=" + cursor + "&": `"previous_cursor":null,"next_cursor":"` + cursor + `"`,
	} {
		response := requestReport(fakeReports{}, path)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), want) {
			t.Errorf("%s: got %d %s, want %s", path, response.Code, response.Body, want)
		}
		expectFailure(t, requestReport(fakeReports{err: errors.New("no database")}, path), http.StatusInternalServerError, "internal")
	}
}

func TestInvalidReportPeriods(t *testing.T) {
	for query, want := range map[string]string{
		"from=2026-12-31":                         `["to"]`,
		"to=2026-12-31":                           `["from"]`,
		"from=31.12.2026&to=2026-02-30":           `["from","to"]`,
		"from=2027-01-02&to=2027-01-01":           `["from","to"]`,
		"from=2026-01-01&to=2027-01-02":           `["from","to"]`,
		"from=2026-12-01&to=2026-12-31&cursor=ab": `["cursor"]`,
	} {
		paths := []string{"/reports/campaigns?"}
		if !strings.Contains(query, "cursor") {
			paths = append(paths, "/reports/summary?")
		}
		for _, path := range paths {
			response := requestReport(fakeReports{}, path+query)
			expectFailure(t, response, http.StatusBadRequest, "invalid_filter")
			if !strings.Contains(response.Body.String(), `"details":`+want) {
				t.Errorf("%s: got %s, want %s", path+query, response.Body, want)
			}
		}
	}
}

// Today is the one in Turkey, where the next day begins at 21:00 UTC.
func TestDefaultReportPeriod(t *testing.T) {
	for now, want := range map[string][]string{
		"2027-01-02T20:59:59Z": {"2026-12-04", "2027-01-02"},
		"2027-01-02T21:00:00Z": {"2026-12-05", "2027-01-03"},
	} {
		at, err := time.Parse(time.RFC3339, now)
		if err != nil {
			t.Fatal(err)
		}
		period, invalid := readPeriod(url.Values{"from": {""}}, at)
		if got := []string{period.From.Format(time.DateOnly), period.To.Format(time.DateOnly)}; invalid != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %v and %v, want %v", now, got, invalid, want)
		}
	}
}
