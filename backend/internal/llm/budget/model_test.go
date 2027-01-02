package budget

import (
	"context"
	"errors"
	"testing"

	"smart-campaign-composer/internal/compose"
)

type fakeModel struct{ calls int }

func (m *fakeModel) ProposeSegment(context.Context, compose.SegmentRequest) ([]byte, error) {
	m.calls++
	return nil, nil
}

func (m *fakeModel) RewriteText(context.Context, compose.RewriteRequest, func(string) error) error {
	m.calls++
	return nil
}

func (m *fakeModel) PlanEdit(context.Context, compose.EditRequest) ([]byte, error) {
	m.calls++
	return nil, nil
}

func (m *fakeModel) WriteContent(context.Context, compose.ContentRequest, func(string) error) error {
	m.calls++
	return nil
}

type fakeCounter struct {
	calls int
	err   error
}

func (c *fakeCounter) CountCall(context.Context) (int, error) {
	c.calls++
	return c.calls, c.err
}

func TestBothTasksShareTheLimit(t *testing.T) {
	model := &fakeModel{}
	limited := Limit(model, &fakeCounter{}, 2)

	_, segmentErr := limited.ProposeSegment(t.Context(), compose.SegmentRequest{})
	contentErr := limited.WriteContent(t.Context(), compose.ContentRequest{}, nil)
	if err := errors.Join(segmentErr, contentErr); err != nil {
		t.Fatalf("refused a call below the limit: %v", err)
	}
	if err := limited.WriteContent(t.Context(), compose.ContentRequest{}, nil); !errors.Is(err, compose.ErrModelLimit) {
		t.Errorf("got error %v, want %v", err, compose.ErrModelLimit)
	}
	if model.calls != 2 {
		t.Errorf("the model was asked %d times, want 2", model.calls)
	}
}

func TestEditsCountToo(t *testing.T) {
	model := &fakeModel{}
	limited := Limit(model, &fakeCounter{}, 2)
	_, planErr := limited.PlanEdit(t.Context(), compose.EditRequest{})
	if err := errors.Join(planErr, limited.RewriteText(t.Context(), compose.RewriteRequest{}, nil)); err != nil {
		t.Fatalf("refused a call below the limit: %v", err)
	}
	_, planErr = limited.PlanEdit(t.Context(), compose.EditRequest{})
	rewriteErr := limited.RewriteText(t.Context(), compose.RewriteRequest{}, nil)
	if !errors.Is(planErr, compose.ErrModelLimit) || !errors.Is(rewriteErr, compose.ErrModelLimit) || model.calls != 2 {
		t.Errorf("got errors %v and %v after %d calls", planErr, rewriteErr, model.calls)
	}
}

func TestNothingIsSpentWithoutCounting(t *testing.T) {
	model := &fakeModel{}
	limited := Limit(model, &fakeCounter{err: errors.New("no redis")}, 2)
	if _, err := limited.ProposeSegment(t.Context(), compose.SegmentRequest{}); !errors.Is(err, compose.ErrModelUnavailable) {
		t.Errorf("got error %v, want %v", err, compose.ErrModelUnavailable)
	}
	if model.calls != 0 {
		t.Error("the model was asked")
	}
}
