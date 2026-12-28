// Package claude asks the Claude API for campaign parts.
package claude

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"smart-campaign-composer/internal/compose"
)

// maxTokens leaves room for thinking, which counts toward the same limit.
const maxTokens = 8000

//go:embed segment_prompt.md
var segmentPrompt string

// Model answers with a Claude model. The SDK retries temporary API errors.
type Model struct {
	client anthropic.Client
	name   string
	logger *slog.Logger
}

func New(apiKey, modelName string, logger *slog.Logger, options ...option.RequestOption) *Model {
	options = append([]option.RequestOption{option.WithAPIKey(apiKey)}, options...)
	return &Model{client: anthropic.NewClient(options...), name: modelName, logger: logger}
}

// segmentInput is encoded as JSON, so quotes or tags inside the brief cannot
// break out of their field and look like a part of the prompt.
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

// askForJSON returns an answer that follows the schema but is not verified.
func (m *Model) askForJSON(ctx context.Context, systemPrompt string, input any, answerSchema schema) ([]byte, error) {
	encodedInput, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("encode input: %w", err)
	}

	startedAt := time.Now()
	message, err := m.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     m.name,
		MaxTokens: maxTokens,
		System:    []anthropic.TextBlockParam{{Text: systemPrompt}},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(string(encodedInput))),
		},
		OutputConfig: anthropic.OutputConfigParam{
			Effort: anthropic.OutputConfigEffortMedium,
			Format: anthropic.JSONOutputFormatParam{Schema: answerSchema},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", compose.ErrModelUnavailable, err)
	}
	m.logAnswer(ctx, message, time.Since(startedAt))
	return readAnswer(message)
}

// logAnswer leaves out the brief and the answer: they belong to the customer.
// The message ID identifies the call when talking to Anthropic support.
func (m *Model) logAnswer(ctx context.Context, message *anthropic.Message, duration time.Duration) {
	m.logger.InfoContext(ctx, "claude answered",
		"message_id", message.ID,
		"model", message.Model,
		"stop_reason", message.StopReason,
		"input_tokens", message.Usage.InputTokens,
		"output_tokens", message.Usage.OutputTokens,
		"duration_ms", duration.Milliseconds(),
	)
}

func readAnswer(message *anthropic.Message) ([]byte, error) {
	switch message.StopReason {
	case anthropic.StopReasonEndTurn:
	case anthropic.StopReasonRefusal:
		return nil, compose.ErrRefused
	default:
		return nil, fmt.Errorf("%w: stopped with %q", compose.ErrUnusableAnswer, message.StopReason)
	}

	var answer strings.Builder
	for _, block := range message.Content {
		if text, ok := block.AsAny().(anthropic.TextBlock); ok {
			answer.WriteString(text.Text)
		}
	}
	return []byte(answer.String()), nil
}
