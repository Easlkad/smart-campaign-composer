package mock

import (
	"strings"

	"smart-campaign-composer/internal/content"
)

// angleText is the main thought of text B. OFFER stands for the offer.
type angleText struct{ subject, thought string }

var turkishAngles = map[content.Angle]angleText{
	content.Benefit:   {"Alışverişin daha avantajlı: OFFER", "Alışverişin şimdi daha avantajlı: OFFER senin."},
	content.Curiosity: {"{{first_name}}, bunu gördün mü?", "Senin için ne hazırladık dersin? Cevap: OFFER."},
	content.Urgency:   {"Erteleme: OFFER hazır", "Bu işi sonraya bırakma: OFFER hazır, hemen kullan."},
	content.Reminder:  {"Küçük bir hatırlatma: OFFER", "Aklından çıkmış olabilir, hatırlatalım: OFFER duruyor."},
}

var englishAngles = map[content.Angle]angleText{
	content.Benefit:   {"Get more for your money: OFFER", "You get more for your money: OFFER is yours."},
	content.Curiosity: {"{{first_name}}, have you seen this?", "Can you guess what we have for you? The answer: OFFER."},
	content.Urgency:   {"Do not put it off: OFFER is ready", "Do not leave it for later: OFFER is ready, use it now."},
	content.Reminder:  {"A small reminder: OFFER", "It may have slipped your mind, so here is a reminder: OFFER is still there."},
}

func writeAngle(angle content.Angle, language, discount string) content.Content {
	text, offer, greeting, ending := englishAngles[angle], englishOffer(discount), "Hi", "Best wishes"
	if language == "tr" {
		text, offer, greeting, ending = turkishAngles[angle], turkishOffer(discount), "Merhaba", "Sevgiler"
	}
	fill := func(text string) string { return strings.ReplaceAll(text, "OFFER", offer) }
	return content.Content{
		SMS:          greeting + " {{first_name}}! " + fill(text.thought),
		EmailSubject: fill(text.subject),
		EmailBody:    greeting + " {{first_name}},\n\n" + fill(text.thought) + "\n\n" + ending,
	}
}
