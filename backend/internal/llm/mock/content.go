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

var discount = regexp.MustCompile(`%\s?\d{1,2}`)

// WriteContent fills a fixed Turkish text with the discount of the brief. It does
// not say anything about the customers, so it fits every rule.
func (m Model) WriteContent(ctx context.Context, request compose.ContentRequest, onPiece func(string) error) error {
	offer := "sana özel fırsatlar"
	if found := discount.FindString(request.Brief); found != "" {
		offer = found + " indirim"
	}
	answer, err := json.Marshal(content.Content{
		SMS:          "Merhaba {{first_name}}, " + offer + " seni bekliyor! Kaçırmadan göz at.",
		EmailSubject: "{{first_name}}, " + offer + " seni bekliyor",
		EmailBody: "Merhaba {{first_name}},\n\nSeni yeniden aramızda görmek isteriz: " + offer +
			" seni bekliyor.\n\nSevgiler",
	})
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

func wait(ctx context.Context, delay time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}
