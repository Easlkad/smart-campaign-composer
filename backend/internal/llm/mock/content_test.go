package mock

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

type contentStore struct{ fixedVocabulary }

func (contentStore) SampleRecipients(context.Context, segment.Rule, int) ([]content.Recipient, error) {
	return nil, nil
}

func (contentStore) LongestValues(context.Context, segment.Rule) (content.Recipient, error) {
	return content.Recipient{FirstName: "Muhammed Abdurrahman"}, nil
}

func TestMockContentIsReadyToSend(t *testing.T) {
	for _, brief := range []string{"%30 indirim duyur", "Yeni sezonu duyur"} {
		pieces := 0
		draft, err := compose.NewContentComposer(Model{}, contentStore{}).Compose(
			t.Context(), brief, segment.Rule{}, func(compose.ContentProgress) error { pieces++; return nil })
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", brief, err)
		}
		if len(draft.Problems)+len(draft.Warnings) != 0 {
			t.Errorf("%s: unexpected findings: %+v %+v", brief, draft.Problems, draft.Warnings)
		}
		if pieces < 10 {
			t.Errorf("%s: got %d pieces, want a gradual answer", brief, pieces)
		}
		if strings.Contains(brief, "%30") != strings.Contains(draft.Content.SMS, "%30") {
			t.Errorf("%s: wrong discount in %q", brief, draft.Content.SMS)
		}
	}
}

func TestMockStopsWhenTheRequestIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := Model{PieceDelay: time.Hour}.WriteContent(ctx, compose.ContentRequest{Brief: "brief"}, func(string) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want %v", err, context.Canceled)
	}
}
