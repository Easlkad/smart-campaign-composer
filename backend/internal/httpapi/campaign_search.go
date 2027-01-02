package httpapi

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"smart-campaign-composer/internal/campaign"
)

const maxSearchLength = 200

// turkishTime has been the same all year since 2016.
var turkishTime = time.FixedZone("Europe/Istanbul", 3*60*60)

// invalidFilterError names the parameters that are wrong.
type invalidFilterError struct{ Parameters []string }

func (e *invalidFilterError) Error() string {
	return "these parameters are not valid: " + strings.Join(e.Parameters, ", ")
}

type searchResponse struct {
	Campaigns      []campaign.Summary `json:"campaigns"`
	Total          int                `json:"total"`
	TotalIsMinimum bool               `json:"total_is_minimum"`
	PreviousCursor *string            `json:"previous_cursor"`
	NextCursor     *string            `json:"next_cursor"`
}

func (h campaignHandler) search(w http.ResponseWriter, r *http.Request) {
	search, err := readSearch(r.URL.Query())
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	page, err := h.service.Search(r.Context(), search)
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, searchResponse{
		Campaigns: page.Campaigns, Total: page.Total, TotalIsMinimum: page.TotalIsMinimum,
		PreviousCursor: encodeCursor(page.Previous), NextCursor: encodeCursor(page.Next),
	})
}

func (h campaignHandler) listCreators(w http.ResponseWriter, r *http.Request) {
	creators, err := h.service.Creators(r.Context())
	if err != nil {
		writeError(r.Context(), w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]campaign.Person{"creators": creators})
}

// readSearch treats an empty parameter like a missing one.
func readSearch(query url.Values) (campaign.Search, error) {
	var invalid []string
	check := func(name string, ok bool) {
		if !ok {
			invalid = append(invalid, name)
		}
	}
	search := campaign.Search{Text: strings.TrimSpace(query.Get("q")), CreatedBy: query.Get("created_by")}
	check("q", isSearchable(search.Text))
	check("created_by", isSearchable(search.CreatedBy))

	for _, value := range query["status"] {
		if value != "" {
			search.States = append(search.States, campaign.State(value))
		}
	}
	check("status", !slices.ContainsFunc(search.States, func(state campaign.State) bool { return !slices.Contains(campaign.States, state) }))

	sort := query.Get("sort")
	search.OldestFirst = sort == "oldest"
	check("sort", sort == "" || sort == "newest" || search.OldestFirst)

	from, fromOK := readDay(query.Get("created_from"))
	to, toOK := readDay(query.Get("created_to"))
	inOrder := from.IsZero() || to.IsZero() || !from.After(to)
	check("created_from", fromOK && inOrder)
	check("created_to", toOK && inOrder)
	search.CreatedFrom = from
	if !to.IsZero() {
		search.CreatedBefore = to.AddDate(0, 0, 1)
	}

	var cursorOK bool
	search.Cursor, cursorOK = decodeCursor(query.Get("cursor"))
	check("cursor", cursorOK)
	if len(invalid) > 0 {
		return campaign.Search{}, &invalidFilterError{Parameters: invalid}
	}
	return search, nil
}

// isSearchable refuses what Postgres cannot store, and so cannot look for.
func isSearchable(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0) && utf8.RuneCountInString(text) <= maxSearchLength
}

// readDay returns the beginning of the day, or zero for an empty text.
func readDay(text string) (time.Time, bool) {
	if text == "" {
		return time.Time{}, true
	}
	day, err := time.ParseInLocation(time.DateOnly, text, turkishTime)
	return day, err == nil
}

// The text of a cursor is "n:" or "p:", for the next or the previous page, and
// the ID of a campaign. It is encoded so that nobody builds their own.
var cursorPattern = regexp.MustCompile("^([np]):([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$")

func encodeCursor(cursor *campaign.Cursor) *string {
	if cursor == nil {
		return nil
	}
	direction := "n:"
	if cursor.Backwards {
		direction = "p:"
	}
	return new(base64.RawURLEncoding.EncodeToString([]byte(direction + cursor.CampaignID)))
}

func decodeCursor(text string) (*campaign.Cursor, bool) {
	if text == "" {
		return nil, true
	}
	decoded, err := base64.RawURLEncoding.DecodeString(text)
	parts := cursorPattern.FindSubmatch(decoded)
	if err != nil || parts == nil {
		return nil, false
	}
	return &campaign.Cursor{CampaignID: string(parts[2]), Backwards: string(parts[1]) == "p"}, true
}
