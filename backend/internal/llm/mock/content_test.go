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

func (contentStore) SampleRecipients(context.Context, segment.Rule, content.Readers, int) ([]content.Recipient, error) {
	return nil, nil
}

func (contentStore) LongestValues(context.Context, segment.Rule) (content.Recipient, error) {
	return content.Recipient{FirstName: "Muhammed Abdurrahman"}, nil
}

func TestMockContentIsReadyToSend(t *testing.T) {
	for _, tt := range []struct{ brief, language, want string }{
		{"%30 indirim duyur", "tr", "%30 indirim"},
		{"%30 indirim duyur", "en", "30% off"},
		{"Announce 15% off", "tr", "%15 indirim"},
		{"Yeni sezonu duyur", "tr", "sana özel fırsatlar"},
		{"Yeni sezonu duyur", "en", "a special offer"},
	} {
		brief := tt.brief
		task := compose.Task{Brief: brief, Readers: content.Readers{Language: tt.language, MainLanguage: "tr"}}
		pieces := 0
		draft, err := compose.NewContentComposer(Model{}, contentStore{}).Compose(
			t.Context(), task, func(compose.ContentProgress) error { pieces++; return nil })
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", brief, err)
		}
		if len(draft.Problems)+len(draft.Warnings) != 0 {
			t.Errorf("%s: unexpected findings: %+v %+v", brief, draft.Problems, draft.Warnings)
		}
		if pieces < 10 {
			t.Errorf("%s: got %d pieces, want a gradual answer", brief, pieces)
		}
		if !strings.Contains(draft.Content.SMS, tt.want) {
			t.Errorf("%s in %s: got %q, want %q in it", brief, tt.language, draft.Content.SMS, tt.want)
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
