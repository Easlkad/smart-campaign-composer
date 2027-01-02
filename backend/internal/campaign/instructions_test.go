package campaign

import (
	"errors"
	"reflect"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
)

func TestInstructionsCanOnlyBeRemoved(t *testing.T) {
	shorter := compose.Instruction{Text: "Kısalt", Scope: &compose.Scope{Languages: []string{"tr"}}}
	warmer := compose.Instruction{Text: "Daha samimi"}
	everywhere := compose.Instruction{Text: "Kısalt"}
	current := []compose.Instruction{shorter, warmer}
	for name, tt := range map[string]struct {
		chosen  []compose.Instruction
		want    []compose.Instruction
		changes int
	}{
		"not mentioned": {nil, current, 0},
		"all kept":      {current, current, 0},
		"one removed":   {[]compose.Instruction{warmer}, []compose.Instruction{warmer}, 1},
		"all removed":   {[]compose.Instruction{}, []compose.Instruction{}, 1},
		"a new one":     {[]compose.Instruction{shorter, warmer, {Text: "Yeni"}}, nil, 0},
		"a wider one":   {[]compose.Instruction{everywhere}, nil, 0},
		"one twice":     {[]compose.Instruction{warmer, warmer}, nil, 0},
		"another order": {[]compose.Instruction{warmer, shorter}, nil, 0},
	} {
		store := &fakeStore{saved: Campaign{Version: 1, Origin: Origin{Language: "tr"}, Draft: Draft{Texts: validTexts, Instructions: current}}}
		service := NewService(store, fakeAudience{}, nil, content.Languages{"tr", "en"})
		got, err := service.Update(t.Context(), "id", "ada", 1, KnownRequest{}, Draft{Texts: validTexts, Instructions: tt.chosen})
		if errors.Is(err, ErrInvalidContent) != (tt.want == nil) || store.changes != tt.changes {
			t.Errorf("%s: got %d changes, error %v", name, store.changes, err)
		}
		if tt.want != nil && !reflect.DeepEqual(got.Instructions, tt.want) {
			t.Errorf("%s: got %+v, want %+v", name, got.Instructions, tt.want)
		}
		if tt.changes == 1 && !Compare(store.lastEdit.Before.Snapshot(), store.lastEdit.After).Instructions {
			t.Errorf("%s: the history does not show it", name)
		}
	}
	_, err := NewService(&fakeStore{}, fakeAudience{}, nil, content.Languages{"tr"}).
		Create(t.Context(), "ada", Origin{Brief: "brief", Language: "tr"}, Draft{Texts: validTexts, Instructions: current})
	if !errors.Is(err, ErrInvalidContent) {
		t.Errorf("a new campaign: got error %v", err)
	}
}
