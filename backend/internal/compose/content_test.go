package compose

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/validation"
)

// writingModel streams its answer in pieces of the given size.
type writingModel struct {
	answer    string
	pieceSize int
	err       error
	called    bool
	request   ContentRequest
}

func (m *writingModel) WriteContent(_ context.Context, request ContentRequest, onPiece func(string) error) error {
	m.called = true
	m.request = request
	for rest := []rune(m.answer); len(rest) > 0; {
		size := min(m.pieceSize, len(rest))
		if err := onPiece(string(rest[:size])); err != nil {
			return err
		}
		rest = rest[size:]
	}
	return m.err
}

type contentStore struct{ fixedVocabulary }

func (contentStore) LongestValues(context.Context, segment.Rule) (content.Recipient, error) {
	return content.Recipient{FirstName: "Abdurrahman", LastName: "Yılmaz", City: "İstanbul"}, nil
}

func (contentStore) HasReaders(context.Context, segment.Rule, content.Readers) (bool, error) {
	return true, nil
}

func (contentStore) SampleRecipients(context.Context, segment.Rule, content.Readers, int) ([]content.Recipient, error) {
	return []content.Recipient{
		{FirstName: "Abdurrahman", LastName: "Yılmaz", City: "İstanbul"},
		{FirstName: "Can", LastName: "Ay", City: "Van"},
	}, nil
}

func toJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func taskFor(brief string) Task {
	return Task{Brief: brief, Readers: content.Readers{Language: "tr", MainLanguage: "tr"}}
}

func ignoreProgress(ContentProgress) error { return nil }

func TestContentIsStreamedWithoutLosingText(t *testing.T) {
	written := content.Content{
		SMS:          `Merhaba {{first_name}}, "%30" indirim \ şimdi!`,
		EmailSubject: "Şehrine özel 🎉",
		EmailBody:    "Merhaba,\n\nGörüşmek üzere 👋",
	}
	escapedEmoji := strings.NewReplacer("🎉", `\ud83c\udf89`, "👋", `\ud83d\udc4b`)

	for name, answer := range map[string]string{
		"plain":         toJSON(t, written),
		"escaped emoji": escapedEmoji.Replace(toJSON(t, written)),
	} {
		for _, pieceSize := range []int{1, 7, 1000} {
			streamed := map[string]string{}
			lengths := map[string]int{}
			model := &writingModel{answer: answer, pieceSize: pieceSize}

			draft, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(
				t.Context(), taskFor("%30 indirim"), func(progress ContentProgress) error {
					streamed[progress.Field] += progress.Text
					lengths[progress.Field] = progress.Length
					return nil
				})
			if err != nil {
				t.Fatalf("%s, pieces of %d: unexpected error: %v", name, pieceSize, err)
			}
			if draft.Content != written {
				t.Errorf("%s, pieces of %d: got draft %+v", name, pieceSize, draft.Content)
			}
			for _, field := range written.Fields() {
				if streamed[field.Name] != field.Text {
					t.Errorf("%s, pieces of %d: streamed %q, want %q", name, pieceSize, streamed[field.Name], field.Text)
				}
			}
			if want := len([]rune(`Merhaba Abdurrahman, "%30" indirim \ şimdi!`)); lengths["sms"] != want {
				t.Errorf("%s, pieces of %d: got sms length %d, want %d", name, pieceSize, lengths["sms"], want)
			}
			if len(draft.Problems)+len(draft.Warnings) != 0 {
				t.Errorf("unexpected findings: %+v %+v", draft.Problems, draft.Warnings)
			}
		}
	}
}

func TestTheModelKnowsTheEditedRuleAndTheLanguage(t *testing.T) {
	model := &writingModel{answer: toJSON(t, content.Content{SMS: "a"}), pieceSize: 10}
	rule := segment.Rule{Conditions: []segment.Condition{segment.Orders{Count: segment.AtLeast(1), WithinDays: 90}}}

	task := Task{Brief: " brief ", Rule: rule, Readers: content.Readers{Language: "en", MainLanguage: "tr"}}
	if _, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(t.Context(), task, ignoreProgress); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := (ContentRequest{Brief: "brief", Rule: rule, Language: "en"}); !reflect.DeepEqual(model.request, want) {
		t.Errorf("the model got %+v, want %+v", model.request, want)
	}
}

func TestTooLongContentIsReturnedWithItsProblem(t *testing.T) {
	answer := toJSON(t, content.Content{SMS: strings.Repeat("a", 161), EmailSubject: "Konu", EmailBody: "Metin"})

	draft, err := NewContentComposer(&writingModel{answer: answer, pieceSize: 10}, contentStore{}, nil, content.Languages{"tr", "en"}).
		Compose(t.Context(), taskFor("brief"), ignoreProgress)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(draft.Problems) != 1 || draft.Problems[0].Path != "sms" || draft.Problems[0].Value != "1" {
		t.Errorf("got problems %+v, want one extra character in sms", draft.Problems)
	}
	if want := (FieldSize{Length: 161, Limit: 160}); draft.Sizes["sms"] != want {
		t.Errorf("got size %+v, want %+v", draft.Sizes["sms"], want)
	}
	if len(draft.Content.SMS) != 161 {
		t.Error("the text was cut")
	}
}

func TestCheckReviewsAnEditedText(t *testing.T) {
	edited := content.Content{SMS: "Merhaba {{first_name}}, %50 indirim", EmailSubject: "Konu", EmailBody: "{{link}}"}

	draft, err := NewContentComposer(&writingModel{}, contentStore{}, nil, content.Languages{"tr", "en"}).
		Check(t.Context(), taskFor("%30 indirim"), edited)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if draft.Content != edited {
		t.Errorf("the text was changed to %+v", draft.Content)
	}
	if want := len("Merhaba Abdurrahman, %50 indirim"); draft.Sizes["sms"].Length != want {
		t.Errorf("got sms length %d, want %d", draft.Sizes["sms"].Length, want)
	}
	if len(draft.Previews) != 2 {
		t.Fatalf("got previews %+v, want 2", draft.Previews)
	}
	want := Preview{
		FirstName: "Can", LastName: "Ay", City: "Van",
		Content: content.Content{SMS: "Merhaba Can, %50 indirim", EmailSubject: "Konu", EmailBody: "{{link}}"},
	}
	if draft.Previews[1] != want {
		t.Errorf("got preview %+v, want %+v", draft.Previews[1], want)
	}
	if len(draft.Problems) != 1 || draft.Problems[0].Path != "email_body" {
		t.Errorf("got problems %+v, want one for email_body", draft.Problems)
	}
	if len(draft.Warnings) != 1 || draft.Warnings[0].Path != "sms" {
		t.Errorf("got warnings %+v, want one for sms", draft.Warnings)
	}
}

func TestInventedDiscountsAreReported(t *testing.T) {
	tests := []struct {
		brief, sms string
		want       []string
	}{
		{"%30 indirim", "%30 indirim", nil},
		{"yüzde 30 indirim", "30% indirim", nil},
		{"%30 indirim", "%50 indirim, %50!", []string{"50"}},
		{"%30 indirim", "%3 indirim", []string{"3"}},
		{"indirim", "%20 ve %10", []string{"20", "10"}},
		{"3 kez alanlara", "30 gün boyunca", nil},
	}
	for _, tt := range tests {
		var want []validation.Problem
		for _, value := range tt.want {
			want = append(want, validation.Problem{
				Path: "sms", Message: "mentions " + value + "%, which is not in the brief", Code: "invented_discount", Value: value,
			})
		}
		got := findInventedDiscounts(tt.brief, content.Content{SMS: tt.sms})
		if len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Errorf("brief %q, sms %q: got %+v, want %+v", tt.brief, tt.sms, got, want)
		}
	}
}

func TestComposeContentFails(t *testing.T) {
	unknownCityRule := segment.Rule{Conditions: []segment.Condition{segment.City{Cities: []string{"Atlantis"}}}}
	var invalidRule *validation.Error

	t.Run("blank brief", func(t *testing.T) {
		model := &writingModel{}
		_, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(t.Context(), taskFor(" "), ignoreProgress)
		if !errors.Is(err, ErrInvalidBrief) || model.called {
			t.Errorf("got error %v, model called: %t", err, model.called)
		}
	})
	t.Run("invalid rule", func(t *testing.T) {
		model := &writingModel{}
		task := taskFor("brief")
		task.Rule = unknownCityRule
		_, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(t.Context(), task, ignoreProgress)
		if !errors.As(err, &invalidRule) || model.called {
			t.Errorf("got error %v, model called: %t", err, model.called)
		}
	})
	t.Run("no language", func(t *testing.T) {
		model := &writingModel{}
		_, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(t.Context(), Task{Brief: "brief"}, ignoreProgress)
		if !errors.Is(err, ErrInvalidLanguage) || model.called {
			t.Errorf("got error %v, model called: %t", err, model.called)
		}
	})
	t.Run("refusal halfway", func(t *testing.T) {
		model := &writingModel{answer: `{"sms":"Mer`, pieceSize: 3, err: ErrRefused}
		_, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(t.Context(), taskFor("brief"), ignoreProgress)
		if !errors.Is(err, ErrRefused) {
			t.Errorf("got error %v, want %v", err, ErrRefused)
		}
	})
	t.Run("the model declines", func(t *testing.T) {
		model := &writingModel{answer: `{"declined":"fraud","sms":"Bu metni yazamam","email_subject":"","email_body":""}`, pieceSize: 3}
		_, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(t.Context(), taskFor("brief"), func(progress ContentProgress) error {
			t.Errorf("the excuse was shown: %+v", progress)
			return nil
		})
		var declined *DeclinedError
		if !errors.As(err, &declined) || declined.Reason != "fraud" || !errors.Is(err, ErrRefused) {
			t.Errorf("got error %v, want a DeclinedError", err)
		}
	})
	t.Run("the model does not decline", func(t *testing.T) {
		model := &writingModel{answer: `{"declined":"no","sms":"Merhaba","email_subject":"a","email_body":"b"}`, pieceSize: 3}
		streamed := ""
		draft, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(t.Context(), taskFor("brief"), func(progress ContentProgress) error {
			streamed += progress.Text
			return nil
		})
		if err != nil || draft.Content.SMS != "Merhaba" || streamed != "Merhabaab" {
			t.Errorf("got %+v, streamed %q, error %v", draft.Content, streamed, err)
		}
	})
	t.Run("unreadable answer", func(t *testing.T) {
		for _, answer := range []string{"", "not json", `{"sms":"Mer`, `{"sms":"a","link":"b"}`, `{"declined":"maybe","sms":"a"}`} {
			model := &writingModel{answer: answer, pieceSize: 3}
			_, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(t.Context(), taskFor("brief"), ignoreProgress)
			if !errors.Is(err, ErrUnusableAnswer) {
				t.Errorf("answer %q: got error %v, want %v", answer, err, ErrUnusableAnswer)
			}
		}
	})
	t.Run("reader has left", func(t *testing.T) {
		left := errors.New("connection closed")
		model := &writingModel{answer: `{"sms":"Merhaba"}`, pieceSize: 3}
		_, err := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr", "en"}).Compose(
			t.Context(), taskFor("brief"), func(ContentProgress) error { return left })
		if !errors.Is(err, left) {
			t.Errorf("got error %v, want %v", err, left)
		}
	})
}

func TestCheckComparesTheAudiences(t *testing.T) {
	task := taskFor("brief")
	other := segment.Rule{Conditions: []segment.Condition{segment.Membership{Days: segment.AtLeast(7)}}}
	for name, tt := range map[string]struct {
		writtenFor *segment.Rule
		want       bool
	}{"the same": {&task.Rule, false}, "not said": {nil, false}, "another one": {&other, true}} {
		task.WrittenFor = tt.writtenFor
		draft, err := NewContentComposer(nil, contentStore{}, nil, content.Languages{"tr", "en"}).Check(t.Context(), task, content.Content{SMS: "Merhaba"})
		if err != nil || draft.Outdated != tt.want {
			t.Errorf("%s: got outdated %v and error %v, want %v", name, draft.Outdated, err, tt.want)
		}
	}
}

// readersStore remembers for whom samples were wanted.
type readersStore struct {
	contentStore
	readers *content.Readers
}

func (s readersStore) SampleRecipients(_ context.Context, _ segment.Rule, readers content.Readers, _ int) ([]content.Recipient, error) {
	*s.readers = readers
	return nil, nil
}

func TestSamplesDependOnTheChosenLanguages(t *testing.T) {
	var asked content.Readers
	composer := NewContentComposer(nil, readersStore{readers: &asked}, nil, content.Languages{"tr", "en"})
	for _, tt := range []struct {
		language string
		chosen   []string
		want     []string
	}{
		{"en", nil, []string{"tr", "en"}},
		{"tr", []string{"fr", "tr"}, []string{"tr", "fr"}},
		{"en", []string{"tr", "fr"}, nil},
	} {
		asked = content.Readers{}
		task := Task{Brief: "brief", Readers: content.Readers{Language: tt.language, MainLanguage: "tr", Languages: tt.chosen}}
		_, err := composer.Check(t.Context(), task, content.Content{})
		if !slices.Equal(asked.Languages, tt.want) || errors.Is(err, ErrInvalidLanguages) != (tt.want == nil) {
			t.Errorf("%s of %q: asked for %q, error %v", tt.language, tt.chosen, asked.Languages, err)
		}
	}
}

// unreadStore has nobody who would get the English text.
type unreadStore struct{ contentStore }

func (unreadStore) HasReaders(_ context.Context, _ segment.Rule, readers content.Readers) (bool, error) {
	return readers.Language != "en", nil
}

func TestNothingIsWrittenThatNobodyWouldGet(t *testing.T) {
	for language, want := range map[string]error{"tr": nil, "en": ErrNoReaders} {
		model := &writingModel{answer: toJSON(t, content.Content{SMS: "a"}), pieceSize: 10}
		composer := NewContentComposer(model, unreadStore{}, nil, content.Languages{"tr", "en"})
		task := Task{Brief: "brief", Readers: content.Readers{Language: language, MainLanguage: "tr"}}
		if _, err := composer.Compose(t.Context(), task, ignoreProgress); !errors.Is(err, want) {
			t.Errorf("%s: got error %v, want %v", language, err, want)
		}
		if asked := model.request.Brief != ""; asked != (want == nil) {
			t.Errorf("%s: the model was asked: %t", language, asked)
		}
		if _, err := composer.Check(t.Context(), task, content.Content{}); err != nil {
			t.Errorf("%s: a finished text cannot be checked: %v", language, err)
		}
	}
}

func TestASubjectLikeTheOneOfAIsOnlyAWarning(t *testing.T) {
	original := content.Content{SMS: "Kışlıklarda indirim", EmailSubject: "Kışlık ürünlerde indirim", EmailBody: "Selam"}
	task := Task{
		Brief: "brief", Readers: content.Readers{Language: "tr", MainLanguage: "tr"}, Variant: content.B,
		Alternative: &Alternative{Angle: content.Urgency, Original: original},
	}
	for subject, want := range map[string]string{"Şimdi değerlendir: kışlık ürünlerde indirim": "60", "Dolabını yenile": ""} {
		written := content.Content{SMS: "Son günler", EmailSubject: subject, EmailBody: "Kaçırma"}
		model := &writingModel{answer: toJSON(t, written), pieceSize: 10}
		composer := NewContentComposer(model, contentStore{}, nil, content.Languages{"tr"})

		composed, err := composer.Compose(t.Context(), task, ignoreProgress)
		checked, checkErr := composer.Check(t.Context(), task, written)
		if err != nil || checkErr != nil {
			t.Fatal(err, checkErr)
		}
		for _, draft := range []ContentDraft{composed, checked} {
			got := ""
			for _, warning := range draft.Warnings {
				if warning.Code == codeSimilarToA && warning.Path == "email_subject" {
					got = warning.Value
				}
			}
			if got != want || len(draft.Problems) != 0 {
				t.Errorf("%s: got warning %q and problems %v, want %q", subject, got, draft.Problems, want)
			}
		}
	}
}
