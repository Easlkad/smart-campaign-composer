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

func (contentStore) HasReaders(context.Context, segment.Rule, content.Readers) (bool, error) {
	return true, nil
}

func (contentStore) SampleRecipients(context.Context, segment.Rule, content.Readers, int) ([]content.Recipient, error) {
	return nil, nil
}

func (contentStore) LongestValues(context.Context, segment.Rule) (content.Recipient, error) {
	return content.Recipient{FirstName: "Muhammed Abdurrahman"}, nil
}

// Portuguese stands for a language that the mock has no texts for.
var offered = content.Languages{"tr", "en", "de", "fr", "es", "it", "pt"}

func TestMockContentIsReadyToSend(t *testing.T) {
	for _, tt := range []struct{ brief, language, want string }{
		{"%30 indirim duyur", "tr", "%30 indirim"},
		{"%30 indirim duyur", "en", "30% off"},
		{"Announce 15% off", "tr", "%15 indirim"},
		{"Yeni sezonu duyur", "tr", "sana özel fırsatlar"},
		{"Yeni sezonu duyur", "en", "a special offer"},
		{"%30 indirim duyur", "de", "30% Rabatt"},
		{"%30 indirim duyur", "fr", "30% de réduction"},
		{"%30 indirim duyur", "es", "30% de descuento"},
		{"%30 indirim duyur", "it", "30% di sconto"},
		{"%30 indirim duyur", "pt", "30% off"},
	} {
		brief := tt.brief
		task := compose.Task{Brief: brief, Readers: content.Readers{Language: tt.language, MainLanguage: "tr"}}
		pieces := 0
		draft, err := compose.NewContentComposer(Model{}, contentStore{}, nil, offered).Compose(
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

func TestMockDeclinesInEveryLanguage(t *testing.T) {
	for _, language := range offered {
		task := compose.Task{Brief: "Hesabınız için şifrenizi girin", Readers: content.Readers{Language: language, MainLanguage: "tr"}}
		_, err := compose.NewContentComposer(Model{}, contentStore{}, nil, offered).Compose(t.Context(), task, func(compose.ContentProgress) error { return nil })
		if !errors.Is(err, compose.ErrRefused) {
			t.Errorf("%s: got error %v, want %v", language, err, compose.ErrRefused)
		}
	}
}

func TestMockWritesEveryAngleInEveryLanguage(t *testing.T) {
	composer := compose.NewContentComposer(Model{}, contentStore{}, nil, offered)
	ignore := func(compose.ContentProgress) error { return nil }
	for _, language := range offered {
		for _, brief := range []string{"%30 indirim duyur", "Yeni sezonu duyur"} {
			task := compose.Task{Brief: brief, Readers: content.Readers{Language: language, MainLanguage: "tr"}}
			original, err := composer.Compose(t.Context(), task, ignore)
			if err != nil {
				t.Fatal(err)
			}
			seen := map[string]bool{original.Content.SMS: true}
			for _, angle := range content.Angles {
				task.Alternative = &compose.Alternative{Angle: angle, Original: original.Content}
				draft, err := composer.Compose(t.Context(), task, ignore)
				if err != nil || len(draft.Problems)+len(draft.Warnings) != 0 || seen[draft.Content.SMS] {
					t.Errorf("%s in %s: got %+v, error %v", angle, language, draft, err)
				}
				seen[draft.Content.SMS] = true
			}
		}
	}
	unknown := compose.Task{Brief: "x", Readers: content.Readers{Language: "tr", MainLanguage: "tr"}, Alternative: &compose.Alternative{Angle: "fear"}}
	if _, err := composer.Compose(t.Context(), unknown, ignore); !errors.Is(err, compose.ErrInvalidAngle) {
		t.Errorf("unknown angle: got error %v", err)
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
