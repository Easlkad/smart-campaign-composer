package mock

import (
	_ "embed"
	"encoding/json"
	"strings"

	"smart-campaign-composer/internal/content"
)

//go:embed texts.json
var encodedTexts []byte

var textsIn = mustLoadTexts()

// texts are the sentences of one language. PERCENT stands for the discount, and
// OFFER for the discount or, without one, for the general offer.
type texts struct {
	Discount string `json:"discount"`
	Offer    string `json:"offer"`
	Greeting string `json:"greeting"`
	Ending   string `json:"ending"`

	First     thought `json:"first"`
	Benefit   thought `json:"benefit"`
	Curiosity thought `json:"curiosity"`
	Urgency   thought `json:"urgency"`
	Reminder  thought `json:"reminder"`
}

type thought struct {
	Subject string `json:"subject"`
	Thought string `json:"thought"`
}

func mustLoadTexts() map[string]texts {
	var loaded map[string]texts
	if err := json.Unmarshal(encodedTexts, &loaded); err != nil {
		panic(err)
	}
	return loaded
}

// write answers in English when the mock does not know the language. Without an
// angle it is the first text of a campaign.
func write(language string, angle content.Angle, discount string) content.Content {
	known, ok := textsIn[language]
	if !ok {
		known = textsIn["en"]
	}
	offer := known.Offer
	if discount != "" {
		offer = strings.ReplaceAll(known.Discount, "PERCENT", discount)
	}
	fill := func(text string) string { return strings.ReplaceAll(text, "OFFER", offer) }
	chosen := known.choose(angle)
	return content.Content{
		SMS:          known.Greeting + " {{first_name}}! " + fill(chosen.Thought),
		EmailSubject: fill(chosen.Subject),
		EmailBody:    known.Greeting + " {{first_name}},\n\n" + fill(chosen.Thought) + "\n\n" + known.Ending,
	}
}

func (t texts) choose(angle content.Angle) thought {
	switch angle {
	case content.Benefit:
		return t.Benefit
	case content.Curiosity:
		return t.Curiosity
	case content.Urgency:
		return t.Urgency
	case content.Reminder:
		return t.Reminder
	default:
		return t.First
	}
}
