package claude

import (
	"context"
	_ "embed"
	"slices"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

//go:embed edit_prompt.md
var editPrompt string

type editInput struct {
	Instruction    string             `json:"instruction"`
	Brief          string             `json:"brief"`
	Rule           segment.Rule       `json:"rule"`
	MainLanguage   string             `json:"main_language"`
	Languages      []string           `json:"languages"`
	Available      []string           `json:"available_languages"`
	ABTest         content.Angle      `json:"ab_test"`
	Texts          []compose.EditText `json:"texts"`
	Scope          *compose.Scope     `json:"scope"`
	RejectedAnswer string             `json:"rejected_answer,omitempty"`
	Problem        string             `json:"problem,omitempty"`
}

func (m *Model) PlanEdit(ctx context.Context, request compose.EditRequest) ([]byte, error) {
	input := editInput{
		Instruction: request.Instruction, Brief: request.Brief, Rule: request.Rule, MainLanguage: request.MainLanguage,
		Languages: request.Languages, Available: request.Available, ABTest: request.AngleB, Texts: request.Texts, Scope: request.Scope,
	}
	if request.Correction != nil {
		input.RejectedAnswer, input.Problem = request.Correction.RejectedAnswer, request.Correction.Problem
	}
	return m.askForJSON(ctx, editPrompt+rulePrompt+correctionPrompt, input, editSchema(request.Vocabulary))
}

// editSchema lets the model divide the instruction before it writes the rule.
func editSchema(vocabulary segment.Vocabulary) schema {
	text := schema{"type": "string"}
	target := object(schema{
		"language": text,
		"variant":  enum([]string{string(content.A), string(content.B)}),
		"fields":   array(enum(compose.TextFields)),
	})
	part := schema{
		"type": "object",
		"properties": struct {
			Quote  schema `json:"quote"`
			Kind   schema `json:"kind"`
			Reason schema `json:"reason"`
			Texts  schema `json:"texts"`
			From   schema `json:"translate_from"`
			Count  schema `json:"count"`
		}{
			text, schema{"type": "string", "enum": compose.PartKinds},
			schema{"type": "string", "enum": slices.Concat([]compose.UnfulfilledReason{compose.NoReason}, compose.ReportableReasons)},
			array(target), text, schema{"type": "integer"},
		},
		"required":             []string{"quote", "kind", "reason", "texts", "translate_from", "count"},
		"additionalProperties": false,
	}
	return schema{
		"type": "object",
		"properties": struct {
			Declined schema `json:"declined"`
			Parts    schema `json:"parts"`
			Rule     schema `json:"rule"`
		}{schema{"type": "string", "enum": compose.DeclineReasons}, array(part), ruleSchema()},
		"required":             []string{"declined", "parts", "rule"},
		"additionalProperties": false,
		"$defs":                schema{"condition": conditionSchema(vocabulary)},
	}
}
