package httpapi

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/campaign"
)

func TestReadSearch(t *testing.T) {
	const id = "0198c1f2-0000-7000-8000-00000000abcd"
	next, previous := encodeCursor(&campaign.Cursor{CampaignID: id}), encodeCursor(&campaign.Cursor{CampaignID: id, Backwards: true})
	for query, want := range map[string]campaign.Search{
		"":                                       {},
		"q=&status=&sort=&cursor=&created_from=": {},
		"q=+%2530+ş+":                            {Text: "%30 ş"},
		"status=draft&status=sending":            {States: []campaign.State{campaign.StateDraft, campaign.StateSending}},
		"created_by=ada&sort=oldest":             {CreatedBy: "ada", OldestFirst: true},
		"sort=newest&cursor=" + *next:            {Cursor: &campaign.Cursor{CampaignID: id}},
		"cursor=" + *previous:                    {Cursor: &campaign.Cursor{CampaignID: id, Backwards: true}},
		// Both days are included, by Turkish time.
		"created_from=2026-12-31&created_to=2026-12-31": {
			CreatedFrom:   time.Date(2026, 12, 31, 0, 0, 0, 0, turkishTime),
			CreatedBefore: time.Date(2027, 1, 1, 0, 0, 0, 0, turkishTime),
		},
	} {
		values, err := url.ParseQuery(query)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := readSearch(values); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, error %v, want %+v", query, got, err, want)
		}
	}
}

func TestInvalidFilters(t *testing.T) {
	for query, want := range map[string]string{
		"status=draft&status=sent":                      `["status"]`,
		"sort=name":                                     `["sort"]`,
		"created_from=31.12.2026":                       `["created_from"]`,
		"created_to=2026-02-30":                         `["created_to"]`,
		"created_from=2027-01-02&created_to=2027-01-01": `["created_from","created_to"]`,
		"cursor=abc":                                    `["cursor"]`,
		"cursor=eDowMTk4":                               `["cursor"]`,
		"q=" + strings.Repeat("a", 201):                 `["q"]`,
		"q=a%00b&created_by=%ff&sort=x":                 `["q","created_by","sort"]`,
	} {
		response := requestCampaign(fakeCampaigns{}, http.MethodGet, "/campaigns/search?"+query, "")
		expectFailure(t, response, http.StatusBadRequest, "invalid_filter")
		if !strings.Contains(response.Body.String(), `"details":`+want) {
			t.Errorf("%s: got %s, want %s", query, response.Body, want)
		}
	}
	if response := requestCampaign(fakeCampaigns{}, http.MethodGet, "/campaigns/search?q="+strings.Repeat("%C5%9F", 200), ""); response.Code != http.StatusOK {
		t.Errorf("200 Turkish letters: got %d %s", response.Code, response.Body)
	}
}

func TestSearchAnswer(t *testing.T) {
	response := requestCampaign(fakeCampaigns{}, http.MethodGet, "/campaigns/search?q=indirim", "")
	for _, want := range []string{"Text:indirim", `"total":1000,"total_is_minimum":true,"previous_cursor":null,"next_cursor":"`} {
		if !strings.Contains(response.Body.String(), want) {
			t.Errorf("%s is missing in %s", want, response.Body)
		}
	}
}
