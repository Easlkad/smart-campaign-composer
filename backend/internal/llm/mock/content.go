package mock

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"time"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
)

const pieceLength = 5

// asksForPasswords lets the refusal of a brief be tried without an API key.
var asksForPasswords = regexp.MustCompile(`(?i)şifre(ni|nizi|lerini) (gir|yaz|gönder)|(enter|send) (your|their) password`)

// WriteContent fills a fixed text with the discount of the brief. It does not
// say anything about the customers, so it fits every rule.
func (m Model) WriteContent(ctx context.Context, request compose.ContentRequest, onPiece func(string) error) error {
	write := writeEnglish
	if request.Language == "tr" {
		write = writeTurkish
	}
	if request.Alternative != nil {
		write = func(discount string) content.Content {
			return writeAngle(request.Alternative.Angle, request.Language, discount)
		}
	}
	answer, err := json.Marshal(write(findDiscount(request.Brief)))
	if asksForPasswords.MatchString(request.Brief) {
		answer = []byte(`{"declined":"fraud","sms":"","email_subject":"","email_body":""}`)
	}
	if err != nil {
		return err
	}

	for piece := range slices.Chunk([]rune(string(answer)), pieceLength) {
		if err := wait(ctx, m.PieceDelay); err != nil {
			return err
		}
		if err := onPiece(string(piece)); err != nil {
			return err
		}
	}
	return nil
}

func writeTurkish(discount string) content.Content {
	offer := turkishOffer(discount)
	return content.Content{
		SMS:          "Merhaba {{first_name}}, " + offer + " seni bekliyor! Kaçırmadan göz at.",
		EmailSubject: "{{first_name}}, " + offer + " seni bekliyor",
		EmailBody: "Merhaba {{first_name}},\n\nSeni yeniden aramızda görmek isteriz: " + offer +
			" seni bekliyor.\n\nSevgiler",
	}
}

// writeEnglish also serves the languages that the mock does not know.
func writeEnglish(discount string) content.Content {
	offer := englishOffer(discount)
	return content.Content{
		SMS:          "Hi {{first_name}}, " + offer + " is waiting for you! Take a look.",
		EmailSubject: "{{first_name}}, " + offer + " is waiting for you",
		EmailBody: "Hi {{first_name}},\n\nWe would love to see you again: " + offer +
			" is waiting for you.\n\nBest wishes",
	}
}

func turkishOffer(discount string) string {
	if discount == "" {
		return "sana özel fırsatlar"
	}
	return "%" + discount + " indirim"
}

func englishOffer(discount string) string {
	if discount == "" {
		return "a special offer"
	}
	return discount + "% off"
}

func wait(ctx context.Context, delay time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}
