package claude

import (
	"encoding/json"
	"testing"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

func TestSchemaHasOnlyTheFieldsToWrite(t *testing.T) {
	got, err := json.Marshal(contentSchema([]string{"sms"})["properties"])
	if want := `{"declined":{"enum":["no","fraud","deception","illegal","hate_or_threat","personal_data","other"],"type":"string"},"sms":{"type":"string"}}`; err != nil || string(got) != want {
		t.Errorf("got %s, error %v", got, err)
	}
}

func TestRewriteInputIsComplete(t *testing.T) {
	got, err := json.Marshal(newRewriteInput(compose.RewriteRequest{
		Brief: "brief", Rule: segment.Rule{Conditions: []segment.Condition{}}, Source: content.Content{SMS: "Selam"}, SourceLanguage: "tr",
		Language: "de", Fields: []string{"sms"}, Option: 1, Options: 1, Alternative: &compose.Alternative{Angle: content.Urgency},
	}))
	const want = `{"text":{"sms":"Selam","email_subject":"","email_body":""},"source_language":"tr","language":"de","fields":["sms"],"wishes":[],` +
		`"brief":"brief","audience":{"conditions":[]},"option":1,"options":1,"angle":"urgency","original":{"sms":"","email_subject":"","email_body":""}}`
	if err != nil || string(got) != want {
		t.Errorf("got %s, error %v, want %s", got, err, want)
	}
}
