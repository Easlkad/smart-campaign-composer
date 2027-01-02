package claude

import (
	"encoding/json"
	"strings"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

func TestPlanEditSendsTheCampaignWithoutItsCustomers(t *testing.T) {
	model, sent := newTestModel(t, "end_turn")
	request := compose.EditRequest{
		EditTask: compose.EditTask{
			Instruction: "Kısalt", Scope: &compose.Scope{Channels: []compose.Channel{compose.SMS}}, Brief: "brief",
			Rule: segment.Rule{Conditions: []segment.Condition{}}, MainLanguage: "tr", Languages: []string{"tr"}, AngleB: content.Urgency,
			Texts: []compose.EditText{{Language: "tr", Variant: content.A, Content: content.Content{SMS: "Selam {{first_name}}"}}},
		},
		Available: []string{"tr", "de"}, Vocabulary: testVocabulary,
		Correction: &compose.Correction{RejectedAnswer: "{}", Problem: "rule is required"},
	}
	if _, err := model.PlanEdit(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	const want = `{"instruction":"Kısalt","brief":"brief","rule":{"conditions":[]},"main_language":"tr","languages":["tr"],"available_languages":["tr","de"],` +
		`"ab_test":"urgency","texts":[{"language":"tr","variant":"a","sms":"Selam {{first_name}}","email_subject":"","email_body":""}],` +
		`"scope":{"channels":["sms"]},"rejected_answer":"{}","problem":"rule is required"}`
	if input := sent.Messages[0].Content[0].Text; input != want {
		t.Errorf("got input %s, want %s", input, want)
	}
	for _, explained := range []string{"You plan how to change", "A rule has two parts", `"rejected_answer" field`} {
		if !strings.Contains(sent.System[0].Text, explained) {
			t.Errorf("the prompt does not say %q", explained)
		}
	}
	schema, err := json.Marshal(sent.OutputConfig.Format.Schema)
	if err != nil || !strings.Contains(string(schema), "İstanbul") || strings.Contains(string(schema), "out_of_scope") {
		t.Errorf("got schema %s, error %v", schema, err)
	}
}
