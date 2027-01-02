package metrics

import (
	"context"
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/compose"
)

var llmBuckets = []float64{0.5, 1, 2, 3, 5, 8, 13, 20, 30, 60, 90}

const (
	taskSegment = "segment"
	taskContent = "content"
	taskEdit    = "edit"
	taskRewrite = "rewrite"
)

const (
	resultAnswered = "answered"
	// Calls that did not help the marketer, see monitoring/alerts.yml.
	resultUnusable    = "unusable"
	resultLimited     = "limited"
	resultUnavailable = "unavailable"
	resultError       = "error"
)

var countedFromZero = []string{resultAnswered, resultUnusable, resultLimited, resultUnavailable, resultError}

// Model is everything that the application asks a language model for.
type Model interface {
	compose.SegmentModel
	compose.ContentModel
	compose.EditModel
	compose.RewriteModel
}

// LLM measures the calls to a language model.
type LLM struct {
	model     Model
	duration  *prometheus.HistogramVec
	firstText *prometheus.HistogramVec
}

func NewLLM(registry prometheus.Registerer, model Model) *LLM {
	duration := newHistogram(registry, "llm_request_duration_seconds",
		"Time until an answer of the language model was complete.", llmBuckets, "task", "result")
	for _, task := range []string{taskSegment, taskContent, taskEdit, taskRewrite} {
		for _, result := range countedFromZero {
			// Prometheus sees only a change, so the first call needs a zero before it.
			duration.WithLabelValues(task, result)
		}
	}
	return &LLM{
		model:    model,
		duration: duration,
		firstText: newHistogram(registry, "llm_first_text_seconds",
			"Time until the first text of a streamed answer.", llmBuckets),
	}
}

func (l *LLM) ProposeSegment(ctx context.Context, request compose.SegmentRequest) ([]byte, error) {
	startedAt := time.Now()
	answer, err := l.model.ProposeSegment(ctx, request)
	l.observe(ctx, taskSegment, startedAt, err)
	return answer, err
}

func (l *LLM) WriteContent(ctx context.Context, request compose.ContentRequest, onPiece func(string) error) error {
	return l.measureStream(ctx, taskContent, onPiece, func(onPiece func(string) error) error {
		return l.model.WriteContent(ctx, request, onPiece)
	})
}

func (l *LLM) RewriteText(ctx context.Context, request compose.RewriteRequest, onPiece func(string) error) error {
	return l.measureStream(ctx, taskRewrite, onPiece, func(onPiece func(string) error) error {
		return l.model.RewriteText(ctx, request, onPiece)
	})
}

func (l *LLM) measureStream(ctx context.Context, task string, onPiece func(string) error, stream func(func(string) error) error) error {
	startedAt := time.Now()
	started := false
	err := stream(func(piece string) error {
		if !started {
			started = true
			l.firstText.WithLabelValues().Observe(time.Since(startedAt).Seconds())
		}
		return onPiece(piece)
	})
	l.observe(ctx, task, startedAt, err)
	return err
}

func (l *LLM) PlanEdit(ctx context.Context, request compose.EditRequest) ([]byte, error) {
	startedAt := time.Now()
	answer, err := l.model.PlanEdit(ctx, request)
	l.observe(ctx, taskEdit, startedAt, err)
	return answer, err
}

func (l *LLM) observe(ctx context.Context, task string, startedAt time.Time, err error) {
	l.duration.WithLabelValues(task, llmResult(ctx, err)).Observe(time.Since(startedAt).Seconds())
}

func llmResult(ctx context.Context, err error) string {
	switch {
	case err == nil:
		return resultAnswered
	case errors.Is(ctx.Err(), context.Canceled):
		return "cancelled"
	case errors.Is(err, compose.ErrRefused):
		return "refused"
	case errors.Is(err, compose.ErrUnusableAnswer):
		return resultUnusable
	case errors.Is(err, compose.ErrModelLimit):
		return resultLimited
	case errors.Is(err, compose.ErrModelUnavailable):
		return resultUnavailable
	default:
		return resultError
	}
}

const (
	directionInput  = "input"
	directionOutput = "output"
)

// Tokens counts what the calls to the language model cost.
type Tokens struct{ count *prometheus.CounterVec }

func NewTokens(registry prometheus.Registerer) *Tokens {
	count := newCounter(registry, "llm_tokens_total", "Tokens of answered calls to the language model.", "direction")
	for _, direction := range []string{directionInput, directionOutput} {
		count.WithLabelValues(direction) // The first call needs a zero before it as well.
	}
	return &Tokens{count: count}
}

func (t *Tokens) AddTokens(input, output int64) {
	t.count.WithLabelValues(directionInput).Add(float64(input))
	t.count.WithLabelValues(directionOutput).Add(float64(output))
}
