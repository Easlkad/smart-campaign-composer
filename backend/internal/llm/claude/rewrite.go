package claude

import (
	"context"
	_ "embed"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

//go:embed rewrite_prompt.md
var rewritePrompt string

type rewriteInput struct {
	Text           content.Content              `json:"text"`
	SourceLanguage string                       `json:"source_language"`
	Language       string                       `json:"language"`
	Fields         []string                     `json:"fields"`
	Wishes         []compose.WrittenInstruction `json:"wishes"`
	Brief          string                       `json:"brief"`
	Instructions   []compose.WrittenInstruction `json:"instructions,omitempty"`
	Audience       segment.Rule                 `json:"audience"`
	Option         int                          `json:"option"`
	Options        int                          `json:"options"`
	*compose.Alternative
}

func (m *Model) RewriteText(ctx context.Context, request compose.RewriteRequest, onPiece func(string) error) error {
	return m.streamJSON(ctx, rewritePrompt, newRewriteInput(request), contentSchema(request.Fields), onPiece)
}

func newRewriteInput(request compose.RewriteRequest) rewriteInput {
	return rewriteInput{
		Text: request.Source, SourceLanguage: request.SourceLanguage, Language: request.Language, Fields: request.Fields,
		Wishes: append([]compose.WrittenInstruction{}, request.Wishes...), Brief: request.Brief, Instructions: request.Instructions,
		Audience: request.Rule, Option: request.Option, Options: request.Options, Alternative: request.Alternative,
	}
}
