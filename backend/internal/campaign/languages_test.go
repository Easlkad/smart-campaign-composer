package campaign

import (
	"errors"
	"slices"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
)

func TestTheLanguagesOfACampaign(t *testing.T) {
	offered := content.Languages{"tr", "en", "fr"}
	tests := []struct {
		name            string
		chosen, current []string
		want            []string
	}{
		{"a new campaign without a choice", nil, nil, []string{"de", "tr", "en", "fr"}},
		{"an edit without a choice", nil, []string{"de", "fr"}, []string{"de", "fr"}},
		{"the main language comes first", []string{"fr", "de"}, nil, []string{"de", "fr"}},
		{"only the main language, which is not offered", []string{"de"}, nil, []string{"de"}},
		{"without the main language", []string{"fr"}, nil, nil},
		{"no language at all", []string{}, nil, nil},
		{"one twice", []string{"de", "fr", "fr"}, nil, nil},
		{"no code", []string{"de", "French"}, nil, nil},
		{"not offered", []string{"de", "es"}, nil, nil},
		{"not offered anymore, but already there", []string{"de", "es"}, []string{"de", "es"}, []string{"de", "es"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewService(&fakeStore{}, fakeAudience{}, nil, offered)
			got, err := service.chooseLanguages("de", tt.chosen, tt.current)
			if !slices.Equal(got, tt.want) || (tt.want == nil) != errors.Is(err, compose.ErrInvalidLanguages) {
				t.Errorf("got %q, error %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestOnlyChosenLanguagesNeedAndMayHaveAText(t *testing.T) {
	french := Text{Language: "fr", Variant: content.A, Content: validContent}
	store := &fakeStore{saved: Campaign{Version: 1, CreatedBy: bySomeone, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: validTexts, Languages: []string{"tr"}}}}
	service := NewService(store, fakeAudience{languages: []string{"tr", "fr"}}, nil, content.Languages{"tr", "fr"})

	withFrench := Draft{Texts: append(slices.Clone(validTexts), french)}
	if _, err := service.Update(t.Context(), "id", "ada", 1, KnownRequest{}, withFrench); !errors.Is(err, ErrInvalidContent) {
		t.Errorf("a text in a language that was not chosen: got error %v", err)
	}
	if _, err := service.Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: true}); err != nil {
		t.Errorf("French was not chosen: got error %v", err)
	}
	store.saved.Languages = []string{"tr", "fr"}
	_, err := service.Approve(t.Context(), "id", someone, Approval{Version: 1, EveryoneAccepted: true})
	if missing, ok := errors.AsType[*MissingTextsError](err); !ok || !slices.Equal(missing.Languages, []string{"fr"}) {
		t.Errorf("French was chosen: got error %v", err)
	}
}

func TestChoosingLanguagesIsAnEdit(t *testing.T) {
	store := &fakeStore{saved: Campaign{Version: 1, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: validTexts}}}
	service := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en", "fr"})
	for _, tt := range []struct {
		chosen  []string
		changes int
	}{{nil, 0}, {[]string{"en", "tr"}, 0}, {[]string{"tr", "fr"}, 1}} {
		if _, err := service.Update(t.Context(), "id", "ada", 1, KnownRequest{}, Draft{Texts: validTexts, Languages: tt.chosen}); err != nil || store.changes != tt.changes {
			t.Errorf("%q: got %d changes, error %v", tt.chosen, store.changes, err)
		}
	}
	changes := Compare(store.lastEdit.Before.Snapshot(), store.lastEdit.After)
	if !changes.Languages || changes.Rule || len(changes.Texts) != 0 {
		t.Errorf("got %+v, want only other languages", changes)
	}
}

func TestAnOldVersionMayHaveALanguageThatIsGone(t *testing.T) {
	old := Snapshot{Draft: Draft{Texts: validTexts, Languages: []string{"tr", "es"}}}
	for name, tt := range map[string]struct {
		current []string
		refused bool
	}{
		"nobody offers it anymore":  {[]string{"tr"}, true},
		"the campaign still has it": {[]string{"tr", "es", "en"}, false},
	} {
		store := &fakeStore{
			saved:     Campaign{Version: 2, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: validTexts, Languages: tt.current}},
			revisions: map[int]Snapshot{1: old},
		}
		_, err := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"}).Restore(t.Context(), "id", "ada", Restoration{Version: 2, From: 1})
		if errors.Is(err, ErrInvalidContent) != tt.refused || (store.changes == 1) == tt.refused {
			t.Errorf("%s: got error %v and %d changes", name, err, store.changes)
		}
	}
}
