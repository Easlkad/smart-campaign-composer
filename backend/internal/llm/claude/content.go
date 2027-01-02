package claude

import (
	"context"
	_ "embed"
	"slices"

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

// instructionsPrompt is added only when there are some, for the same reason.
//
//go:embed instructions_prompt.md
var instructionsPrompt string

type contentInput struct {
	Brief    string       `json:"brief"`
	Audience segment.Rule `json:"audience"`
	Language string       `json:"language"`
	*compose.Alternative
	Instructions []compose.WrittenInstruction `json:"instructions,omitempty"`
}

func (m *Model) WriteContent(ctx context.Context, request compose.ContentRequest, onPiece func(string) error) error {
	input := contentInput{Brief: request.Brief, Audience: request.Rule, Language: request.Language, Alternative: request.Alternative, Instructions: request.Instructions}
	prompt := contentPrompt
	if request.Alternative != nil {
		prompt += variantPrompt
	}
	if len(request.Instructions) > 0 {
		prompt += instructionsPrompt
	}
	return m.streamJSON(ctx, prompt, input, contentSchema(compose.TextFields), onPiece)
}

// contentSchema describes the JSON shape of a text, or of some of its fields. The
// model writes them in the order of the schema, so it decides first whether to
// write. A struct keeps that order, while a map would be sorted by name and put
// the long email body first.
func contentSchema(fields []string) schema {
	text := func(field string) schema {
		if !slices.Contains(fields, field) {
			return nil
		}
		return schema{"type": "string"}
	}
	return schema{
		"type": "object",
		"properties": struct {
			Declined     schema `json:"declined"`
			SMS          schema `json:"sms,omitempty"`
			EmailSubject schema `json:"email_subject,omitempty"`
			EmailBody    schema `json:"email_body,omitempty"`
		}{schema{"type": "string", "enum": compose.DeclineReasons}, text("sms"), text("email_subject"), text("email_body")},
		"required":             append([]string{"declined"}, fields...),
		"additionalProperties": false,
	}
}
