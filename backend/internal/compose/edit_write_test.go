package compose

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"smart-campaign-composer/internal/content"
)

// rewritingModel answers by the language, the variant and the option.
type rewritingModel struct {
	mutex    sync.Mutex
	requests []RewriteRequest
	answer   func(RewriteRequest) (string, error)
}

func (m *rewritingModel) RewriteText(ctx context.Context, request RewriteRequest, onPiece func(string) error) error {
	m.mutex.Lock()
	m.requests = append(m.requests, request)
	m.mutex.Unlock()
	answer, err := m.answer(request)
	if answer == "wait" {
		<-ctx.Done()
		return ctx.Err()
	}
	for piece := range slices.Chunk([]byte(answer), 5) {
		if err := onPiece(string(piece)); err != nil {
			return err
		}
	}
	return err
}

func answering(answer string, err error) *rewritingModel {
	return &rewritingModel{answer: func(RewriteRequest) (string, error) { return answer, err }}
}

func writeEdit(t *testing.T, model *rewritingModel, task EditTask, plan EditPlan, onProgress func(EditProgress) error) ([][]EditedText, error) {
	t.Helper()
	plan.Rule, plan.Languages = task.Rule, append(slices.Clone(task.Languages), "de")
	plan.Alternatives = max(plan.Alternatives, 1)
	composer := NewContentComposer(nil, contentStore{}, nil, content.Languages{"tr", "en", "de"})
	return NewEditWriter(model, composer).Write(t.Context(), task, plan, onProgress)
}

func ignoreEditProgress(EditProgress) error { return nil }

const newText = `{"declined":"no","sms":"yeni","email_subject":"yeni konu","email_body":"yeni gövde"}`

func TestOnlyPlannedFieldsChange(t *testing.T) {
	task := editTask("Kısalt")
	task.Texts[0].Content = content.Content{SMS: "eski", EmailSubject: "eski konu", EmailBody: "eski gövde"}
	var reported []EditProgress
	// The model also writes what it was not asked for.
	got, err := writeEdit(t, answering(newText, nil), task, EditPlan{Texts: []PlannedText{{Language: "tr", Variant: content.A, Fields: []string{"sms"}}}}, func(progress EditProgress) error {
		reported = append(reported, progress)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := (content.Content{SMS: "yeni", EmailSubject: "eski konu", EmailBody: "eski gövde"}); got[0][0].Draft.Content != want {
		t.Errorf("got %+v, want %+v", got[0][0].Draft.Content, want)
	}
	text := ""
	for _, progress := range reported {
		if progress.Field != "sms" || progress.Alternative != 1 || progress.Language != "tr" || progress.Variant != content.A {
			t.Errorf("got progress %+v", progress)
		}
		text += progress.Text
	}
	if text != "yeni" {
		t.Errorf("reported %q", text)
	}
}

func TestATranslationIsMadeFromTheSameVariant(t *testing.T) {
	task := editTask("Almancaya çevir")
	task.Texts[0].SMS, task.Texts[1].SMS = "kaynak a", "kaynak b"
	task.Instructions = []Instruction{{Text: "türkçesi kısa", Scope: &Scope{Languages: []string{"tr"}}}, {Text: "ingilizcesi uzun", Scope: &Scope{Languages: []string{"en"}}}}
	from := "tr"
	model := answering(newText, nil)
	if _, err := writeEdit(t, model, task, EditPlan{Texts: []PlannedText{{Language: "de", Variant: content.B, Fields: TextFields, TranslatedFrom: &from}}}, ignoreEditProgress); err != nil {
		t.Fatal(err)
	}
	request := model.requests[0]
	if request.Source.SMS != "kaynak b" || request.SourceLanguage != "tr" || request.Language != "de" {
		t.Errorf("got request %+v", request)
	}
	if request.Alternative == nil || request.Alternative.Angle != content.Urgency || request.Alternative.Original.SMS != "kaynak a" {
		t.Errorf("got alternative %+v", request.Alternative)
	}
	if len(request.Instructions) != 1 || request.Instructions[0].Text != "türkçesi kısa" {
		t.Errorf("got instructions %+v, want those that the source follows", request.Instructions)
	}
}

func TestEveryAlternativeIsWritten(t *testing.T) {
	model := &rewritingModel{answer: func(request RewriteRequest) (string, error) {
		return `{"sms":"` + string(rune('0'+request.Option)) + `"}`, nil
	}}
	got, err := writeEdit(t, model, editTask("x"), EditPlan{Alternatives: 3, Texts: []PlannedText{{Language: "tr", Variant: content.A, Fields: []string{"sms"}}}}, ignoreEditProgress)
	if err != nil || len(got) != 3 || got[0][0].Draft.Content.SMS != "1" || got[2][0].Draft.Content.SMS != "3" {
		t.Errorf("got %+v, error %v", got, err)
	}
}

// The new text B is compared with the new text A, also when B is ready first.
func TestReviewSeesTheWholeEdit(t *testing.T) {
	task := editTask("x")
	task.Texts[0].EmailSubject = "Bambaşka bir konu"
	model := answering(`{"sms":"%30 indirim","email_subject":"Kışlık ürünlerde indirim","email_body":"g"}`, nil)
	texts := []PlannedText{{Language: "tr", Variant: content.A, Fields: TextFields}, {Language: "tr", Variant: content.B, Fields: TextFields}}
	got, err := writeEdit(t, model, task, EditPlan{Texts: texts, Kept: []Instruction{{Text: "%30 indirim yaz"}}}, ignoreEditProgress)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := got[0][0].Draft.Warnings, got[0][1].Draft.Warnings; len(a) != 0 || len(b) != 1 || b[0].Code != codeSimilarToA {
		t.Errorf("got warnings %+v and %+v", a, b)
	}
}

func TestOneFailedTextStopsTheOthers(t *testing.T) {
	texts := []PlannedText{{Language: "tr", Variant: content.A, Fields: TextFields}, {Language: "en", Variant: content.A, Fields: TextFields}}
	isRefused := func(err error) bool {
		refused, ok := errors.AsType[*InstructionRefusedError](err)
		return ok && refused.Reason != "" && !errors.Is(err, ErrRefused)
	}
	for name, tt := range map[string]struct {
		answer string
		err    error
		check  func(error) bool
	}{
		"unavailable":    {"", ErrModelUnavailable, func(err error) bool { return errors.Is(err, ErrModelUnavailable) }},
		"no JSON":        {"Tamam", nil, func(err error) bool { return errors.Is(err, ErrUnusableAnswer) }},
		"an empty field": {`{"sms":"a","email_subject":"","email_body":"b"}`, nil, func(err error) bool { return errors.Is(err, ErrUnusableAnswer) }},
		"declined":       {`{"declined":"fraud","sms":""}`, nil, isRefused},
		"refused":        {"", ErrRefused, isRefused},
	} {
		model := &rewritingModel{answer: func(request RewriteRequest) (string, error) {
			if request.Language == "en" {
				return "wait", nil
			}
			return tt.answer, tt.err
		}}
		if got, err := writeEdit(t, model, editTask("x"), EditPlan{Texts: texts}, ignoreEditProgress); got != nil || !tt.check(err) {
			t.Errorf("%s: got %+v, error %v", name, got, err)
		}
	}
}

func TestNobodyListensAnymore(t *testing.T) {
	gone := errors.New("the page was closed")
	plan := EditPlan{Texts: []PlannedText{{Language: "tr", Variant: content.A, Fields: TextFields}}}
	if _, err := writeEdit(t, answering(newText, nil), editTask("x"), plan, func(EditProgress) error { return gone }); !errors.Is(err, gone) {
		t.Errorf("got error %v", err)
	}
}
