package campaign

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestTheStartMustBeInTheNextDays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		for name, tt := range map[string]struct {
			at      time.Time
			wantErr error
		}{
			"in the past":    {now.Add(-time.Second), ErrInvalidSchedule},
			"right now":      {now, ErrInvalidSchedule},
			"soon":           {now.Add(time.Second), nil},
			"on the limit":   {now.Add(30 * 24 * time.Hour), nil},
			"over the limit": {now.Add(30*24*time.Hour + time.Second), ErrInvalidSchedule},
		} {
			store := &fakeStore{saved: Campaign{Version: 1, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: validTexts}}}
			_, err := NewService(store, fakeAudience{}).Approve(t.Context(), "id", Approval{Version: 1, ScheduledAt: &tt.at})
			if !errors.Is(err, tt.wantErr) || (store.changes == 1) != (tt.wantErr == nil) {
				t.Errorf("%s: got error %v and %d changes, want %v", name, err, store.changes, tt.wantErr)
			}
		}
	})
}

func TestApprovingAgainNeedsTheSameTime(t *testing.T) {
	// The start may have passed when the request is repeated.
	at := time.Date(2026, 1, 2, 7, 0, 0, 0, time.UTC)
	inIstanbul := at.In(time.FixedZone("+03", 3*60*60))
	later := at.Add(time.Minute)
	for name, tt := range map[string]struct {
		saved, again *time.Time
		wantErr      error
	}{
		"both at once":              {nil, nil, nil},
		"the same time":             {&at, &inIstanbul, nil},
		"another time":              {&at, &later, ErrOtherSchedule},
		"at once instead of a time": {&at, nil, ErrOtherSchedule},
		"a time instead of at once": {nil, &at, ErrOtherSchedule},
	} {
		store := &fakeStore{saved: Campaign{Version: 1, ApprovedAt: &at, ScheduledAt: tt.saved}}
		_, err := NewService(store, fakeAudience{}).Approve(t.Context(), "id", Approval{Version: 1, ScheduledAt: tt.again})
		if !errors.Is(err, tt.wantErr) || store.changes != 0 {
			t.Errorf("%s: got error %v and %d changes, want %v", name, err, store.changes, tt.wantErr)
		}
	}
}
