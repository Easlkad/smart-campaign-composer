package campaign

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

// fakeStore holds one campaign and counts the changes.
type fakeStore struct {
	saved   Campaign
	changes int
}

func (s *fakeStore) Create(_ context.Context, origin Origin, draft Draft) (Campaign, error) {
	s.changes++
	return Campaign{Origin: origin, Draft: draft, Version: 1}, nil
}

func (s *fakeStore) Get(context.Context, string) (Campaign, error) { return s.saved, nil }

func (s *fakeStore) Update(context.Context, string, int, Draft) (Campaign, error) {
	s.changes++
	return s.saved, nil
}

func (s *fakeStore) Approve(context.Context, string, int) (Campaign, error) {
	s.changes++
	return s.saved, nil
}

type fakeAudience struct{}

func (fakeAudience) Vocabulary(context.Context) (segment.Vocabulary, error) {
	return segment.Vocabulary{Cities: []string{"Ankara"}}, nil
}

func (fakeAudience) LongestValues(context.Context, segment.Rule) (content.Recipient, error) {
	return content.Recipient{FirstName: "Abdurrahman"}, nil
}

var (
	validContent = content.Content{SMS: "Merhaba {{first_name}}", EmailSubject: "Konu", EmailBody: "Metin"}
	unknownCity  = segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Atlantis"}}}}
)

func TestDraftsMayHaveProblemsInTheirContent(t *testing.T) {
	store := &fakeStore{}

	got, err := NewService(store, fakeAudience{}).Create(t.Context(), Origin{Brief: " brief "}, Draft{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Brief != "brief" {
		t.Errorf("got brief %q, want it trimmed", got.Brief)
	}
}

func TestInvalidDraftsAreNotSaved(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, fakeAudience{})
	var invalidRule *validation.Error

	if _, err := service.Create(t.Context(), Origin{Brief: " "}, Draft{}); !errors.Is(err, compose.ErrInvalidBrief) {
		t.Errorf("blank brief: got error %v", err)
	}
	if _, err := service.Create(t.Context(), Origin{Brief: "brief"}, Draft{Rule: unknownCity}); !errors.As(err, &invalidRule) {
		t.Errorf("create with an unknown city: got error %v", err)
	}
	if _, err := service.Update(t.Context(), "id", 1, Draft{Rule: unknownCity}); !errors.As(err, &invalidRule) {
		t.Errorf("update with an unknown city: got error %v", err)
	}
	if store.changes != 0 {
		t.Errorf("got %d changes, want none", store.changes)
	}
}

func TestApprove(t *testing.T) {
	approvedAt := time.Now()
	// 153 characters for "Can", but 161 for "Abdurrahman".
	tooLong := content.Content{
		SMS: strings.Repeat("a", 150) + "{{first_name}}", EmailSubject: "Konu", EmailBody: "Metin",
	}

	misunderstood := Origin{Unsupported: []string{"kadın"}}

	tests := []struct {
		name        string
		saved       Campaign
		wantErr     error
		wantChanges int
	}{
		{"a valid draft", Campaign{Version: 3, Draft: Draft{Content: validContent}}, nil, 1},
		{"an older version", Campaign{Version: 4, Draft: Draft{Content: validContent}}, ErrVersionConflict, 0},
		{"a text that is too long for somebody", Campaign{Version: 3, Draft: Draft{Content: tooLong}}, ErrInvalidContent, 0},
		{"everyone by accident", Campaign{Version: 3, Origin: misunderstood, Draft: Draft{Content: validContent}}, ErrUnclearSegment, 0},
		{"the same version again", Campaign{Version: 3, ApprovedAt: &approvedAt}, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{saved: tt.saved}
			_, err := NewService(store, fakeAudience{}).Approve(t.Context(), "id", 3)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
			if store.changes != tt.wantChanges {
				t.Errorf("got %d changes, want %d", store.changes, tt.wantChanges)
			}
		})
	}
}
