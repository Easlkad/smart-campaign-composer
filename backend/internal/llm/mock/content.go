package mock

import (
	"cmp"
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
	var angle content.Angle
	if request.Alternative != nil {
		angle = request.Alternative.Angle
	}
	answer, err := json.Marshal(write(request.Language, angle, findLastDiscount(request.Brief, request.Instructions)))
	if asksForPasswords.MatchString(request.Brief) {
		answer = []byte(`{"declined":"fraud","sms":"","email_subject":"","email_body":""}`)
	}
	if err != nil {
		return err
	}
	return m.stream(ctx, answer, onPiece)
}

func (m Model) stream(ctx context.Context, answer []byte, onPiece func(string) error) error {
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

// findLastDiscount lets a later instruction change the discount of the brief.
func findLastDiscount(brief string, instructions []compose.WrittenInstruction) string {
	last := findDiscount(brief)
	for _, instruction := range instructions {
		last = cmp.Or(findDiscount(instruction.Text), last)
	}
	return last
}

func wait(ctx context.Context, delay time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}
