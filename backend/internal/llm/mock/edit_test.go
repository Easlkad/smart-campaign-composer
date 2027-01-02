package mock

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

type editStore struct{ seededVocabulary }

func (editStore) HasReaders(context.Context, segment.Rule, content.Readers) (bool, error) {
	return true, nil
}

func planWith(t *testing.T, instruction string) (compose.EditPlan, error) {
	t.Helper()
	task := compose.EditTask{
		Instruction: instruction, Brief: "brief", MainLanguage: "tr", Languages: []string{"tr", "en"},
		Rule:  segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}},
		Texts: []compose.EditText{{Language: "tr", Variant: content.A}, {Language: "en", Variant: content.A}},
	}
	return compose.NewEditPlanner(Model{}, editStore{}, offered).Plan(t.Context(), task)
}

func TestMockPlansEdits(t *testing.T) {
	for _, tt := range []struct {
		instruction  string
		cities       []string
		texts        int
		alternatives int
		unfulfilled  int
	}{
		{"İzmir'i de ekle, SMS'i daha samimi yap", []string{"Ankara", "İzmir"}, 2, 1, 0},
		{"Türkçe metni kısalt", []string{"Ankara"}, 1, 1, 0},
		{"Almancaya çevir", []string{"Ankara"}, 1, 1, 0},
		{"Türkçe SMS için 2 alternatif yaz", []string{"Ankara"}, 1, 2, 0},
		{"Kısalt ve yarın gönder", []string{"Ankara"}, 2, 1, 1},
		{"Make the SMS shorter", []string{"Ankara"}, 2, 1, 0},
	} {
		got, err := planWith(t, tt.instruction)
		if err != nil {
			t.Errorf("%s: %v", tt.instruction, err)
			continue
		}
		cities := got.Rule.Conditions[0].(segment.City).Cities
		if !slices.Equal(cities, tt.cities) || len(got.Texts) != tt.texts || got.Alternatives != tt.alternatives || len(got.Unfulfilled) != tt.unfulfilled {
			t.Errorf("%s: got %+v", tt.instruction, got)
		}
	}
	if _, err := planWith(t, "Müşteriler şifrelerini girsin"); !errors.As(err, new(*compose.InstructionRefusedError)) {
		t.Errorf("a harmful instruction: got error %v", err)
	}
}

func TestMockWritesAnotherText(t *testing.T) {
	for option := 1; option <= 3; option++ {
		source := write("tr", content.Angles[0], "20")
		request := compose.RewriteRequest{
			Brief: "%20 indirim", Source: source, Language: "tr", Option: option, Options: 3,
			Wishes: []compose.WrittenInstruction{{Text: "indirimi %30 yap"}},
		}
		answer := ""
		if err := (Model{}).RewriteText(t.Context(), request, func(piece string) error { answer += piece; return nil }); err != nil {
			t.Fatal(err)
		}
		var got content.Content
		if err := json.Unmarshal([]byte(answer), &got); err != nil || got == source || !strings.Contains(got.SMS, "30") {
			t.Errorf("option %d: got %q, error %v", option, answer, err)
		}
	}
}
