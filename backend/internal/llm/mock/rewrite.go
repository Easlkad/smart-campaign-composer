package mock

import (
	"context"
	"encoding/json"
	"slices"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
)

// RewriteText does not understand a wish, apart from a new discount. It answers
// with one of its own texts that differs from the one to change.
func (m Model) RewriteText(ctx context.Context, request compose.RewriteRequest, onPiece func(string) error) error {
	discount := findLastDiscount(request.Brief, slices.Concat(request.Instructions, request.Wishes))
	angles := content.Angles
	if request.Alternative != nil {
		angles = []content.Angle{request.Alternative.Angle}
	}
	var others []content.Content
	for _, angle := range angles {
		if text := write(request.Language, angle, discount); text != request.Source {
			others = append(others, text)
		}
	}
	if len(others) == 0 {
		others = []content.Content{request.Source}
	}
	answer, err := json.Marshal(others[(request.Option-1)%len(others)])
	if err != nil {
		return err
	}
	return m.stream(ctx, answer, onPiece)
}
