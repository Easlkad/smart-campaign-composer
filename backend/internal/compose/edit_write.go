package compose

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

// RewriteRequest is everything the model may know to change one text. It never
// contains customer data.
type RewriteRequest struct {
	Brief string
	Rule  segment.Rule
	// Source is the text to change, or to translate into Language.
	Source         content.Content
	SourceLanguage string
	Language       string
	// Fields are the only ones to write.
	Fields []string
	// Wishes are new. Source already follows the Instructions.
	Wishes       []WrittenInstruction
	Instructions []WrittenInstruction
	// Alternative is set for text B of an A/B test.
	Alternative *Alternative
	// Option is the place of this text among several alternatives, or 1 of 1.
	Option, Options int
}

// RewriteModel writes the fields as JSON, like a ContentModel.
type RewriteModel interface {
	RewriteText(ctx context.Context, request RewriteRequest, onPiece func(string) error) error
}

// EditProgress is the next piece of one field of one text.
type EditProgress struct {
	// Alternative counts from 1.
	Alternative int             `json:"alternative"`
	Language    string          `json:"language"`
	Variant     content.Variant `json:"variant"`
	ContentProgress
}

// EditedText is a text after an edit, together with its review.
type EditedText struct {
	Language string          `json:"language"`
	Variant  content.Variant `json:"variant"`
	Draft    ContentDraft    `json:"draft"`
}

// EditWriter writes the texts of a plan.
type EditWriter struct {
	model    RewriteModel
	composer *ContentComposer
}

func NewEditWriter(model RewriteModel, composer *ContentComposer) *EditWriter {
	return &EditWriter{model: model, composer: composer}
}

// Write returns the changed texts of each alternative. All of them are written at
// the same time, and the first one that fails stops the others: half an edit
// cannot be accepted. OnProgress is never called by two of them at once.
func (w *EditWriter) Write(ctx context.Context, task EditTask, plan EditPlan, onProgress func(EditProgress) error) ([][]EditedText, error) {
	longest, err := LongestValuesFor(ctx, w.composer.store, plan.Rule)
	if err != nil {
		return nil, err
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)

	var writers sync.WaitGroup
	var reporting sync.Mutex
	written := make([][]content.Content, plan.Alternatives)
	for option := range written {
		written[option] = make([]content.Content, len(plan.Texts))
		for i, planned := range plan.Texts {
			writers.Go(func() {
				report := func(progress ContentProgress) error {
					reporting.Lock()
					defer reporting.Unlock()
					if ctx.Err() != nil {
						return context.Cause(ctx)
					}
					return onProgress(EditProgress{Alternative: option + 1, Language: planned.Language, Variant: planned.Variant, ContentProgress: progress})
				}
				text, err := w.rewrite(ctx, newRewriteRequest(task, plan, planned, option+1), longest, report)
				if err != nil {
					stop(err)
					return
				}
				written[option][i] = replaceFields(task.find(planned.Language, planned.Variant), text, planned.Fields)
			})
		}
	}
	writers.Wait()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}

	edited := make([][]EditedText, len(written))
	for option, texts := range written {
		if edited[option], err = w.review(ctx, task, plan, texts); err != nil {
			return nil, err
		}
	}
	return edited, nil
}

func newRewriteRequest(task EditTask, plan EditPlan, planned PlannedText, option int) RewriteRequest {
	source := planned.Language
	if planned.TranslatedFrom != nil {
		source = *planned.TranslatedFrom
	}
	request := RewriteRequest{
		Brief: task.Brief, Rule: plan.Rule, Source: task.find(source, planned.Variant), SourceLanguage: source,
		Language: planned.Language, Fields: planned.Fields, Wishes: planned.Wishes,
		Instructions: selectInstructions(task.Instructions, source, planned.Variant),
		Option:       option, Options: plan.Alternatives,
	}
	if planned.Variant == content.B {
		request.Alternative = &Alternative{Angle: task.AngleB, Original: task.find(source, content.A)}
	}
	return request
}

func (w *EditWriter) rewrite(
	ctx context.Context, request RewriteRequest, longest content.Recipient, onProgress func(ContentProgress) error,
) (content.Content, error) {
	answer := &partialAnswer{longest: longest}
	err := w.model.RewriteText(ctx, request, func(piece string) error {
		for _, progress := range answer.add(piece) {
			if !slices.Contains(request.Fields, progress.Field) {
				continue
			}
			if err := onProgress(progress); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return content.Content{}, fmt.Errorf("rewrite text: %w", asInstructionRefused(err))
	}
	text, err := decodeContent(answer.received)
	if err != nil {
		return content.Content{}, asInstructionRefused(err)
	}
	for _, field := range text.Fields() {
		if field.Text == "" && slices.Contains(request.Fields, field.Name) {
			return content.Content{}, fmt.Errorf("%w: %s is empty", ErrUnusableAnswer, field.Name)
		}
	}
	return text, nil
}

// review runs after all texts are written, because text B is compared with the
// new text A.
func (w *EditWriter) review(ctx context.Context, task EditTask, plan EditPlan, texts []content.Content) ([]EditedText, error) {
	edited := make([]EditedText, 0, len(texts))
	originalIn := func(language string) content.Content {
		for i, planned := range plan.Texts {
			if planned.Language == language && planned.Variant == content.A {
				return texts[i]
			}
		}
		return task.find(language, content.A)
	}
	for i, planned := range plan.Texts {
		checked := Task{
			Brief: task.Brief, Rule: plan.Rule, Variant: planned.Variant,
			Readers:      content.Readers{Language: planned.Language, MainLanguage: task.MainLanguage, Languages: plan.Languages},
			Instructions: slices.Concat(task.Instructions, plan.Kept),
		}
		if planned.Variant == content.B {
			checked.Alternative = &Alternative{Angle: task.AngleB, Original: originalIn(planned.Language)}
		}
		samples, err := w.composer.findSamples(ctx, checked)
		if err != nil {
			return nil, err
		}
		draft, err := w.composer.review(ctx, checked, texts[i], samples)
		if err != nil {
			return nil, err
		}
		edited = append(edited, EditedText{Language: planned.Language, Variant: planned.Variant, Draft: draft})
	}
	return edited, nil
}

// replaceFields keeps every other field exactly as it was, whatever the model
// has written there.
func replaceFields(current, written content.Content, fields []string) content.Content {
	for _, field := range fields {
		switch field {
		case "sms":
			current.SMS = written.SMS
		case "email_subject":
			current.EmailSubject = written.EmailSubject
		case "email_body":
			current.EmailBody = written.EmailBody
		}
	}
	return current
}

// find returns an empty text when the campaign has none.
func (t EditTask) find(language string, variant content.Variant) content.Content {
	for _, text := range t.Texts {
		if text.Language == language && text.Variant == variant {
			return text.Content
		}
	}
	return content.Content{}
}

// asInstructionRefused keeps a refused instruction from closing the campaign.
func asInstructionRefused(err error) error {
	if declined, ok := errors.AsType[*DeclinedError](err); ok {
		return &InstructionRefusedError{Reason: declined.Reason}
	}
	if errors.Is(err, ErrRefused) {
		return &InstructionRefusedError{Reason: "other"}
	}
	return err
}
