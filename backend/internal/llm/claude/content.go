package claude

import (
	"context"
	_ "embed"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/segment"
)

//go:embed content_prompt.md
var contentPrompt string

// variantPrompt is added for text B only, so that an ordinary text is written
// exactly as without A/B tests.
//
//go:embed variant_prompt.md
var variantPrompt string

type contentInput struct {
	Brief    string       `json:"brief"`
	Audience segment.Rule `json:"audience"`
	Language string       `json:"language"`
	*compose.Alternative
}

func (m *Model) WriteContent(ctx context.Context, request compose.ContentRequest, onPiece func(string) error) error {
	input := contentInput{Brief: request.Brief, Audience: request.Rule, Language: request.Language, Alternative: request.Alternative}
	prompt := contentPrompt
	if request.Alternative != nil {
		prompt += variantPrompt
	}
	return m.streamJSON(ctx, prompt, input, contentSchema(), onPiece)
}

// contentSchema describes the JSON shape of content.Content. The model writes
// the fields in the order of the schema. A struct keeps that order, while a
// map would be sorted by name and put the long email body first.
func contentSchema() schema {
	text := schema{"type": "string"}
	return schema{
		"type": "object",
		"properties": struct {
			SMS          schema `json:"sms"`
			EmailSubject schema `json:"email_subject"`
			EmailBody    schema `json:"email_body"`
		}{text, text, text},
		"required":             []string{"sms", "email_subject", "email_body"},
		"additionalProperties": false,
	}
}
