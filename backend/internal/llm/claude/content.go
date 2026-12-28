package claude

import (
	"context"
	_ "embed"
)

//go:embed content_prompt.md
var contentPrompt string

type contentInput struct {
	Brief string `json:"brief"`
}

func (m *Model) WriteContent(ctx context.Context, brief string, onPiece func(string) error) error {
	return m.streamJSON(ctx, contentPrompt, contentInput{Brief: brief}, contentSchema(), onPiece)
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
