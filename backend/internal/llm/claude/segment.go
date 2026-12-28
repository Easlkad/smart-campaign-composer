package claude

import (
	"context"
	_ "embed"

	"smart-campaign-composer/internal/compose"
)

//go:embed segment_prompt.md
var segmentPrompt string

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
	return m.askForJSON(ctx, segmentPrompt, input, segmentSchema(request.Vocabulary))
}
