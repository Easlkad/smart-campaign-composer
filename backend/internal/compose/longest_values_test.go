package compose

import (
	"context"
	"errors"
	"strings"
	"testing"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

// twoAudiences has a customer with a long name who does not live in Ankara.
type twoAudiences struct {
	contentStore
	asked *int
}

func (s twoAudiences) LongestValues(_ context.Context, rule segment.Rule) (content.Recipient, error) {
	*s.asked++
	if len(rule.Conditions) == 0 {
		return content.Recipient{FirstName: strings.Repeat("ş", 20)}, nil
	}
	return content.Recipient{FirstName: "Derya"}, nil
}

func (twoAudiences) HasReaders(context.Context, segment.Rule, content.Readers) (bool, error) {
	return true, nil
}

func (twoAudiences) SampleRecipients(context.Context, segment.Rule, content.Readers, int) ([]content.Recipient, error) {
	return []content.Recipient{{FirstName: "Derya"}}, nil
}

func TestOnlyTheAudienceCanMakeATextTooLong(t *testing.T) {
	ankara := segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}}
	const name = "{{first_name}}"
	for _, tt := range []struct {
		name          string
		rule          segment.Rule
		sms           string
		length, asked int
		tooLong       bool
	}{
		{"fits for all customers", ankara, strings.Repeat("a", 140) + name, 160, 1, false},
		{"too long only outside the audience", ankara, strings.Repeat("a", 141) + name, 146, 2, false},
		{"just fits for the audience", ankara, strings.Repeat("a", 155) + name, 160, 2, false},
		{"too long for the audience", ankara, strings.Repeat("a", 156) + name, 161, 2, true},
		{"too long for everybody", segment.Rule{}, strings.Repeat("a", 141) + name, 161, 2, true},
		{"too long without any name", ankara, strings.Repeat("a", 161), 161, 1, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			asked := 0
			task := taskFor("brief")
			task.Rule = tt.rule
			written := content.Content{SMS: tt.sms, EmailSubject: "Konu", EmailBody: "Metin"}
			draft, err := NewContentComposer(&writingModel{}, twoAudiences{asked: &asked}, nil, content.Languages{"tr", "en"}).Check(t.Context(), task, written)
			if err != nil {
				t.Fatal(err)
			}
			if draft.Sizes["sms"].Length != tt.length || asked != tt.asked || len(draft.Problems) > 0 != tt.tooLong {
				t.Errorf("got length %d after %d questions, problems %+v", draft.Sizes["sms"].Length, asked, draft.Problems)
			}
			// Nobody in the audience has a letter that would need more parts.
			if want := (content.SMSSize{Encoding: "GSM-7", Parts: 1}); !tt.tooLong && draft.SMSSize != want {
				t.Errorf("got sms size %+v, want %+v", draft.SMSSize, want)
			}
		})
	}
}

// noNames fails for the audience, or already for all customers.
type noNames struct{ forEverybody bool }

var errNoNames = errors.New("no names")

func (s noNames) LongestValues(_ context.Context, rule segment.Rule) (content.Recipient, error) {
	if s.forEverybody || len(rule.Conditions) > 0 {
		return content.Recipient{}, errNoNames
	}
	return content.Recipient{FirstName: strings.Repeat("a", 200)}, nil
}

func TestUnknownLengthsAreAnError(t *testing.T) {
	rule := segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Ankara"}}}}
	for _, source := range []noNames{{true}, {false}} {
		if _, err := LongestValuesFor(t.Context(), source, rule, content.Content{SMS: "{{first_name}}"}); !errors.Is(err, errNoNames) {
			t.Errorf("%+v: got error %v", source, err)
		}
	}
}
