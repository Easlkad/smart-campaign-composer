// Package claude asks the Claude API for campaign parts.
package claude

import (
	"context"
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

// Model answers with a Claude model. The SDK retries temporary API errors.
// Inputs are encoded as JSON, so quotes or tags inside a brief cannot break
// out of their field and look like a part of the prompt.
type Model struct {
	client anthropic.Client
	name   string
	usage  UsageRecorder
	logger *slog.Logger
}

// UsageRecorder learns what each answer costs.
type UsageRecorder interface {
	AddTokens(input, output int64)
}

func New(apiKey, modelName string, usage UsageRecorder, logger *slog.Logger, options ...option.RequestOption) *Model {
	options = append([]option.RequestOption{option.WithAPIKey(apiKey)}, options...)
	return &Model{client: anthropic.NewClient(options...), name: modelName, usage: usage, logger: logger}
}

// askForJSON returns an answer that follows the schema but is not verified.
func (m *Model) askForJSON(ctx context.Context, systemPrompt string, input any, answerSchema schema) ([]byte, error) {
	params, err := m.newParams(systemPrompt, input, answerSchema)
	if err != nil {
		return nil, err
	}

	startedAt := time.Now()
	message, err := m.client.Messages.New(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", compose.ErrModelUnavailable, err)
	}
	m.recordAnswer(ctx, message, time.Since(startedAt))
	return readAnswer(message)
}

// streamJSON passes on the pieces of an answer while the model writes it.
// Only a nil error means that the answer is complete.
func (m *Model) streamJSON(ctx context.Context, systemPrompt string, input any, answerSchema schema, onPiece func(string) error) error {
	params, err := m.newParams(systemPrompt, input, answerSchema)
	if err != nil {
		return err
	}

	startedAt := time.Now()
	stream := m.client.Messages.NewStreaming(ctx, params)
	defer stream.Close()

	var message anthropic.Message
	for stream.Next() {
		event := stream.Current()
		if err := message.Accumulate(event); err != nil {
			return fmt.Errorf("%w: %w", compose.ErrUnusableAnswer, err)
		}
		if piece := textOf(event); piece != "" {
			if err := onPiece(piece); err != nil {
				return err
			}
		}
	}
	if err := stream.Err(); err != nil {
		return fmt.Errorf("%w: %w", compose.ErrModelUnavailable, err)
	}
	m.recordAnswer(ctx, &message, time.Since(startedAt))
	return checkStopReason(&message)
}

func textOf(event anthropic.MessageStreamEventUnion) string {
	delta, ok := event.AsAny().(anthropic.ContentBlockDeltaEvent)
	if !ok {
		return ""
	}
	text, ok := delta.Delta.AsAny().(anthropic.TextDelta)
	if !ok {
		return ""
	}
	return text.Text
}

func (m *Model) newParams(systemPrompt string, input any, answerSchema schema) (anthropic.MessageNewParams, error) {
	encodedInput, err := json.Marshal(input)
	if err != nil {
		return anthropic.MessageNewParams{}, fmt.Errorf("encode input: %w", err)
	}
	return anthropic.MessageNewParams{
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
	}, nil
}

// recordAnswer leaves out the brief and the answer: they belong to the customer.
// The message ID identifies the call when talking to Anthropic support.
func (m *Model) recordAnswer(ctx context.Context, message *anthropic.Message, duration time.Duration) {
	m.usage.AddTokens(message.Usage.InputTokens, message.Usage.OutputTokens)
	m.logger.InfoContext(ctx, "claude answered",
		"message_id", message.ID,
		"model", message.Model,
		"stop_reason", message.StopReason,
		"input_tokens", message.Usage.InputTokens,
		"output_tokens", message.Usage.OutputTokens,
		"duration_ms", duration.Milliseconds(),
	)
}

func checkStopReason(message *anthropic.Message) error {
	switch message.StopReason {
	case anthropic.StopReasonEndTurn:
		return nil
	case anthropic.StopReasonRefusal:
		return compose.ErrRefused
	default:
		return fmt.Errorf("%w: stopped with %q", compose.ErrUnusableAnswer, message.StopReason)
	}
}

func readAnswer(message *anthropic.Message) ([]byte, error) {
	if err := checkStopReason(message); err != nil {
		return nil, err
	}

	var answer strings.Builder
	for _, block := range message.Content {
		if text, ok := block.AsAny().(anthropic.TextBlock); ok {
			answer.WriteString(text.Text)
		}
	}
	return []byte(answer.String()), nil
}
