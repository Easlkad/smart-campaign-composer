package claude

import (
	"context"
	_ "embed"

	"smart-campaign-composer/internal/compose"
)

//go:embed segment_prompt.md
var segmentPrompt string

// rulePrompt explains a rule, and is also used to change one.
//
//go:embed rule_prompt.md
var rulePrompt string

//go:embed unsupported_prompt.md
var unsupportedPrompt string

//go:embed correction_prompt.md
var correctionPrompt string

type segmentInput struct {
	Brief          string `json:"brief"`
	RejectedAnswer string `json:"rejected_answer,omitempty"`
	Problem        string `json:"problem,omitempty"`
}

func (m *Model) ProposeSegment(ctx context.Context, request compose.SegmentRequest) ([]byte, error) {
	input := segmentInput{Brief: request.Brief}
	if request.Correction != nil {
		input.RejectedAnswer = request.Correction.RejectedAnswer
		input.Problem = request.Correction.Problem
	}
	return m.askForJSON(ctx, segmentPrompt+rulePrompt+unsupportedPrompt+correctionPrompt, input, segmentSchema(request.Vocabulary))
}
