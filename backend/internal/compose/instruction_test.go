package compose

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"smart-campaign-composer/internal/content"
)

func TestATextGetsOnlyItsOwnInstructions(t *testing.T) {
	model := &writingModel{answer: toJSON(t, content.Content{SMS: "%30 indirim"}), pieceSize: 50}
	composer := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"})
	task := taskFor("%20 indirim duyur")
	task.Variant = content.A
	task.Instructions = []Instruction{
		{Text: "İndirimi %30 yap"},
		{Text: "Kısalt", Scope: &Scope{Languages: []string{"tr"}, Channels: []Channel{SMS}}},
		{Text: "Shorter", Scope: &Scope{Languages: []string{"en"}}},
		{Text: "Yalnızca B", Scope: &Scope{Variants: []content.Variant{content.B}}},
	}
	draft, err := composer.Compose(t.Context(), task, ignoreProgress)
	if err != nil {
		t.Fatal(err)
	}
	want := []WrittenInstruction{{Text: "İndirimi %30 yap"}, {Text: "Kısalt", Channels: []Channel{SMS}}}
	if !reflect.DeepEqual(model.request.Instructions, want) {
		t.Errorf("the model got %+v, want %+v", model.request.Instructions, want)
	}
	if len(draft.Warnings) != 0 {
		t.Errorf("the discount of the instruction counts as invented: %+v", draft.Warnings)
	}

	// The same discount is invented where the instruction does not count.
	task.Instructions[0].Scope = &Scope{Variants: []content.Variant{content.B}}
	checked, err := composer.Check(t.Context(), task, content.Content{SMS: "%30 indirim"})
	if err != nil || len(checked.Warnings) != 1 {
		t.Errorf("got warnings %+v, error %v, want one", checked.Warnings, err)
	}
}

func TestInstructionsAreCheckedBeforeTheModelSeesThem(t *testing.T) {
	eleven := make([]Instruction, 11)
	for i := range eleven {
		eleven[i].Text = "x"
	}
	for name, instructions := range map[string][]Instruction{
		"blank":           {{Text: " "}},
		"too long":        {{Text: strings.Repeat("a", 501)}},
		"too many":        eleven,
		"empty scope":     {{Text: "x", Scope: &Scope{Languages: []string{}}}},
		"unknown channel": {{Text: "x", Scope: &Scope{Channels: []Channel{"fax"}}}},
		"unknown variant": {{Text: "x", Scope: &Scope{Variants: []content.Variant{"c"}}}},
		"personal data":   {{Text: "0532 123 45 67 numarasını yaz"}},
	} {
		model := &writingModel{}
		task := taskFor("brief")
		task.Instructions = instructions
		_, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr"}).Compose(t.Context(), task, ignoreProgress)
		_, personal := errors.AsType[*PersonalDataError](err)
		if personal != (name == "personal data") || !personal && !errors.Is(err, ErrInvalidInstruction) {
			t.Errorf("%s: got error %v", name, err)
		}
		if model.request.Brief != "" {
			t.Errorf("%s: the model was asked", name)
		}
	}
}
