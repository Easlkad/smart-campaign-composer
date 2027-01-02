package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/report"
)

const (
	defaultReportDays = 30
	maxReportDays     = 366
)

// ReportReader reads numbers that were counted before.
type ReportReader interface {
	Current(ctx context.Context) (report.Current, error)
	Summary(ctx context.Context, period report.Period) (report.Summary, error)
	// Campaigns returns the first page when the cursor is nil.
	Campaigns(ctx context.Context, period report.Period, cursor *campaign.Cursor) (report.Page, error)
}

type reportHandler struct {
	reader ReportReader
	logger *slog.Logger
}

type reportedCampaigns struct {
	AsOf           time.Time                 `json:"as_of"`
	Campaigns      []report.CampaignOutcomes `json:"campaigns"`
	PreviousCursor *string                   `json:"previous_cursor"`
	NextCursor     *string                   `json:"next_cursor"`
}

func (h reportHandler) now(w http.ResponseWriter, r *http.Request) {
	current, err := h.reader.Current(r.Context())
	h.answer(w, r, current, err)
}

func (h reportHandler) summary(w http.ResponseWriter, r *http.Request) {
	period, invalid := readPeriod(r.URL.Query(), time.Now())
	if len(invalid) > 0 {
		writeError(r.Context(), w, h.logger, &invalidFilterError{Parameters: invalid})
		return
	}
	summary, err := h.reader.Summary(r.Context(), period)
	h.answer(w, r, summary, err)
}

func (h reportHandler) campaigns(w http.ResponseWriter, r *http.Request) {
	period, invalid := readPeriod(r.URL.Query(), time.Now())
	cursor, ok := decodeCursor(r.URL.Query().Get("cursor"))
	if !ok {
		invalid = append(invalid, "cursor")
	}
	if len(invalid) > 0 {
		writeError(r.Context(), w, h.logger, &invalidFilterError{Parameters: invalid})
		return
	}
	page, err := h.reader.Campaigns(r.Context(), period, cursor)
	h.answer(w, r, reportedCampaigns{
		AsOf: page.AsOf, Campaigns: page.Campaigns, PreviousCursor: encodeCursor(page.Previous), NextCursor: encodeCursor(page.Next),
	}, err)
}

func (h reportHandler) answer(w http.ResponseWriter, r *http.Request, body any, err error) {
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, body)
}

// readPeriod also returns the names of the parameters that are wrong. Without
// any it is the last 30 days, with today.
func readPeriod(query url.Values, now time.Time) (report.Period, []string) {
	fromText, toText := query.Get("from"), query.Get("to")
	if fromText == "" && toText == "" {
		year, month, day := now.In(turkishTime).Date()
		today := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
		return report.Period{From: today.AddDate(0, 0, 1-defaultReportDays), To: today}, nil
	}
	var invalid []string
	from, err := time.Parse(time.DateOnly, fromText)
	if err != nil {
		invalid = append(invalid, "from")
	}
	to, err := time.Parse(time.DateOnly, toText)
	if err != nil {
		invalid = append(invalid, "to")
	}
	period := report.Period{From: from, To: to}
	if len(invalid) == 0 && (from.After(to) || period.Days() > maxReportDays) {
		invalid = []string{"from", "to"}
	}
	return period, invalid
}
