package report

import (
	"reflect"
	"testing"
	"time"
)

func day(text string) time.Time {
	parsed, err := time.Parse(time.DateOnly, text)
	if err != nil {
		panic(err)
	}
	return parsed
}

func TestPreviousPeriod(t *testing.T) {
	for period, want := range map[Period]Period{
		{day("2027-01-02"), day("2027-01-02")}: {day("2027-01-01"), day("2027-01-01")},
		{day("2026-12-04"), day("2027-01-02")}: {day("2026-11-04"), day("2026-12-03")},
	} {
		if got := period.Previous(); got != want || got.Days() != period.Days() {
			t.Errorf("%v: got %v", period, got)
		}
	}
}

func TestSummarize(t *testing.T) {
	counts := []Count{
		{day("2026-12-30"), "sms", Sent, "", 40},
		{day("2026-12-31"), "sms", Failed, "rejected", 4},
		{day("2027-01-01"), "sms", Sent, "", 5},
		{day("2027-01-01"), "email", Sent, "", 6},
		{day("2027-01-02"), "sms", Cancelled, "campaign_stopped", 7},
		{day("2027-01-01"), "sms", Skipped, "no_consent", 1},
		{day("2027-01-02"), "sms", Skipped, "no_consent", 2},
		{day("2027-01-02"), "email", Unknown, "", 9},
	}
	got := Summarize(Period{day("2027-01-01"), day("2027-01-02")}, counts, Campaigns{Current: 3, Previous: 2}, Freshness{AsOf: day("2027-01-02"), Uncounted: 1})
	want := Summary{
		From: "2027-01-01", To: "2027-01-02", AsOf: day("2027-01-02"), Uncounted: 1,
		Totals:   Totals{3, Channels{SMS: Outcomes{Sent: 5, Cancelled: 7, Skipped: 3}, Email: Outcomes{Sent: 6, Unknown: 9}}},
		Previous: Totals{2, Channels{SMS: Outcomes{Sent: 40, Failed: 4}}},
		Days:     []SentOnDay{{"2027-01-01", 5, 6}, {"2027-01-02", 0, 0}},
		Reasons:  []ReasonCount{{"email", Unknown, "", 9}, {"sms", Skipped, "no_consent", 3}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
