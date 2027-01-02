// Package budget limits how often a paid language model is asked.
package budget

import (
	"context"
	"fmt"

	"smart-campaign-composer/internal/compose"
)

// Model is the language model behind the limit.
type Model interface {
	compose.SegmentModel
	compose.ContentModel
	compose.EditModel
	compose.RewriteModel
}

// Counter is shared by every api process.
type Counter interface {
	// CountCall returns the calls of this hour, including the new one.
	CountCall(ctx context.Context) (int, error)
}

// Limited stops asking the model when the hour has used up its calls. The
// limit is for all users together: without a login, somebody who abuses the
// model could simply pretend to be many.
type Limited struct {
	model   Model
	counter Counter
	perHour int
}

func Limit(model Model, counter Counter, perHour int) *Limited {
	return &Limited{model: model, counter: counter, perHour: perHour}
}

func (l *Limited) ProposeSegment(ctx context.Context, request compose.SegmentRequest) ([]byte, error) {
	if err := l.spend(ctx); err != nil {
		return nil, err
	}
	return l.model.ProposeSegment(ctx, request)
}

func (l *Limited) WriteContent(ctx context.Context, request compose.ContentRequest, onPiece func(string) error) error {
	if err := l.spend(ctx); err != nil {
		return err
	}
	return l.model.WriteContent(ctx, request, onPiece)
}

func (l *Limited) PlanEdit(ctx context.Context, request compose.EditRequest) ([]byte, error) {
	if err := l.spend(ctx); err != nil {
		return nil, err
	}
	return l.model.PlanEdit(ctx, request)
}

func (l *Limited) RewriteText(ctx context.Context, request compose.RewriteRequest, onPiece func(string) error) error {
	if err := l.spend(ctx); err != nil {
		return err
	}
	return l.model.RewriteText(ctx, request, onPiece)
}

// spend refuses the call when it cannot be counted: spending without a limit
// is worse than a pause.
func (l *Limited) spend(ctx context.Context) error {
	calls, err := l.counter.CountCall(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", compose.ErrModelUnavailable, err)
	}
	if calls > l.perHour {
		return compose.ErrModelLimit
	}
	return nil
}
