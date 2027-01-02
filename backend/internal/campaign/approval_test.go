package campaign

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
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
			store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: bySomeone, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: validTexts}}}
			_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: true, ScheduledAt: &tt.at})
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
		_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: true, ScheduledAt: tt.again})
		if !errors.Is(err, tt.wantErr) || store.changes != 0 {
			t.Errorf("%s: got error %v and %d changes, want %v", name, err, store.changes, tt.wantErr)
		}
	}
}

func TestTheReadingOfAnOrMustBeAccepted(t *testing.T) {
	city := func(name string) segment.Group {
		return segment.Group{Conditions: []segment.Condition{segment.City{Cities: []string{name}}}}
	}
	rule := segment.Rule{AnyOf: []segment.Group{city("Ankara"), city("İzmir")}}
	for accepted, want := range map[bool]error{false: ErrGroupsNotAccepted, true: nil} {
		store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: bySomeone, Origin: Origin{Language: "tr"}, Draft: Draft{Rule: rule, Texts: validTexts}}}
		_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Approve(t.Context(), "id", someone, Approval{Version: 1, GroupsAccepted: accepted})
		if !errors.Is(err, want) {
			t.Errorf("accepted %v: got error %v, want %v", accepted, err, want)
		}
		if approved := store.changes > 0; approved != accepted {
			t.Errorf("accepted %v, but approved %v", accepted, approved)
		}
	}
}

func TestSendingToEveryoneMustBeAccepted(t *testing.T) {
	ankara := segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}}
	tests := []struct {
		name     string
		rule     segment.Rule
		accepted bool
		want     error
	}{
		{"everyone, not accepted", segment.Rule{}, false, ErrEveryoneNotAccepted},
		{"everyone, accepted", segment.Rule{}, true, nil},
		{"some customers", ankara, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: bySomeone, Origin: Origin{Language: "tr"}, Draft: Draft{Rule: tt.rule, Texts: validTexts}}}
			_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: tt.accepted})
			if !errors.Is(err, tt.want) {
				t.Errorf("got error %v, want %v", err, tt.want)
			}
			if approved := store.changes > 0; approved != (tt.want == nil) {
				t.Errorf("approved: %v", approved)
			}
		})
	}
}

func TestEveryTextMayOnlyLinkToTrustedSites(t *testing.T) {
	for link, allowed := range map[string]bool{"https://magaza.example/yaz": true, "sahte.example": false} {
		texts := slices.Clone(validTexts)
		last := &texts[len(texts)-1]
		last.EmailBody += " " + link
		store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: bySomeone, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: texts}}}

		_, err := NewService(store, fakeAudience{}, content.Sites{"magaza.example"}, content.Languages{"tr", "en"}).
			Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: true})
		_, refused := errors.AsType[*validation.Error](err)
		if refused == allowed || (store.changes == 1) != allowed {
			t.Errorf("%s: got error %v and %d changes", link, err, store.changes)
		}
	}
}
