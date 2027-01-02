package compose

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

// planningModel gives its answers one after the other.
type planningModel struct {
	answers  []string
	requests []EditRequest
}

func (m *planningModel) PlanEdit(_ context.Context, request EditRequest) ([]byte, error) {
	m.requests = append(m.requests, request)
	return []byte(m.answers[min(len(m.requests), len(m.answers))-1]), nil
}

// editStore has nobody who would get an Italian text.
type editStore struct{ fixedVocabulary }

func (editStore) HasReaders(_ context.Context, _ segment.Rule, readers content.Readers) (bool, error) {
	return readers.Language != "it", nil
}

const (
	istanbulRule = `{"conditions":[{"type":"city","cities":["İstanbul"]}]}`
	everyoneRule = `{"conditions":[]}`
	onlySMS      = `["sms"]`
	allFields    = `["sms","email_subject","email_body"]`
)

func target(language, variant, fields string) string {
	return `{"language":"` + language + `","variant":"` + variant + `","fields":` + fields + `}`
}

func part(quote, kind, more string, targets ...string) string {
	return `{"quote":"` + quote + `","kind":"` + kind + `",` + more + `"texts":[` + strings.Join(targets, ",") + `]}`
}

func editAnswerOf(rule string, parts ...string) string {
	return `{"declined":"no","parts":[` + strings.Join(parts, ",") + `],"rule":` + rule + `}`
}

// editTask has texts in Turkish and English, both as an A/B test.
func editTask(instruction string) EditTask {
	task := EditTask{
		Instruction: instruction, Brief: "brief", Rule: segment.Rule{Conditions: []segment.Condition{}},
		MainLanguage: "tr", Languages: []string{"tr", "en"}, AngleB: content.Urgency,
	}
	for _, language := range task.Languages {
		for _, variant := range []content.Variant{content.A, content.B} {
			task.Texts = append(task.Texts, EditText{Language: language, Variant: variant, Content: content.Content{SMS: "x"}})
		}
	}
	return task
}

func plan(task EditTask, answers ...string) (EditPlan, *planningModel, error) {
	model := &planningModel{answers: answers}
	got, err := NewEditPlanner(model, editStore{}, content.Languages{"tr", "en", "de", "it"}).Plan(context.Background(), task)
	return got, model, err
}

// describeTexts writes "tr.a:sms" and, for a translation, "de.a:sms<tr".
func describeTexts(texts []PlannedText) string {
	var all []string
	for _, text := range texts {
		described := text.Language + "." + string(text.Variant) + ":" + strings.Join(text.Fields, "+")
		if text.TranslatedFrom != nil {
			described += "<" + *text.TranslatedFrom
		}
		all = append(all, described)
	}
	return strings.Join(all, " ")
}

func TestAPlanSaysWhatChanges(t *testing.T) {
	const everything = "sms+email_subject+email_body"
	tests := []struct {
		name, instruction, answer string
		scope                     *Scope
		texts                     string
		fulfilled                 []string
		unfulfilled               []Unfulfilled
	}{
		{
			name: "one channel of one text", instruction: "Türkçe SMS'i kısalt",
			answer: editAnswerOf(everyoneRule, part("türkçe sms'i kısalt", "rewrite", "", target("tr", "a", onlySMS))),
			texts:  "tr.a:sms", fulfilled: []string{"türkçe sms'i kısalt"},
		},
		{
			name: "two wishes about one text", instruction: "SMS'i kısalt, emaili resmi yap",
			answer: editAnswerOf(everyoneRule, part("emaili resmi yap", "rewrite", "", target("tr", "a", `["email_body"]`)), part("SMS'i kısalt", "rewrite", "", target("tr", "a", onlySMS))),
			texts:  "tr.a:sms+email_body", fulfilled: []string{"emaili resmi yap", "SMS'i kısalt"},
		},
		{
			name: "the scope wins over the model", instruction: "Kısalt", scope: &Scope{Languages: []string{"en"}, Channels: []Channel{SMS}, Variants: []content.Variant{content.B}},
			answer: editAnswerOf(everyoneRule, part("Kısalt", "rewrite", "", target("tr", "a", allFields), target("en", "a", allFields), target("en", "b", allFields))),
			texts:  "en.b:sms", fulfilled: []string{"Kısalt"},
		},
		{
			name: "everything is outside the scope", instruction: "Emaili kısalt", scope: &Scope{Channels: []Channel{SMS}},
			answer:      editAnswerOf(everyoneRule, part("Emaili kısalt", "rewrite", "", target("tr", "a", `["email_body"]`))),
			unfulfilled: []Unfulfilled{{"Emaili kısalt", OutOfScope}},
		},
		{
			name: "no other customers within a scope", instruction: "İstanbul olsun", scope: &Scope{Languages: []string{"tr"}},
			answer:      editAnswerOf(istanbulRule, part("İstanbul olsun", "rule", "")),
			unfulfilled: []Unfulfilled{{"İstanbul olsun", OutOfScope}},
		},
		{
			name: "a new language gets a whole text", instruction: "Almanca SMS de olsun, kısa yaz",
			answer: editAnswerOf(everyoneRule, part("Almanca SMS de olsun", "translate", "", target("de", "a", onlySMS)), part("kısa yaz", "rewrite", "", target("de", "a", onlySMS))),
			texts:  "de.a:" + everything + "<tr", fulfilled: []string{"Almanca SMS de olsun", "kısa yaz"},
		},
		{
			name: "one channel of an existing translation", instruction: "SMS'i yeniden İngilizceye çevir",
			answer: editAnswerOf(everyoneRule, part("SMS'i yeniden İngilizceye çevir", "translate", "", target("en", "b", onlySMS))),
			texts:  "en.b:sms<tr", fulfilled: []string{"SMS'i yeniden İngilizceye çevir"},
		},
		{
			name: "from another source", instruction: "İngilizceden Almancaya çevir",
			answer: editAnswerOf(everyoneRule, part("İngilizceden Almancaya çevir", "translate", `"translate_from":"en",`, target("de", "a", allFields))),
			texts:  "de.a:" + everything + "<en", fulfilled: []string{"İngilizceden Almancaya çevir"},
		},
		{
			name: "a language that is not offered", instruction: "Arapçaya çevir",
			answer:      editAnswerOf(everyoneRule, part("Arapçaya çevir", "translate", "", target("ar", "a", allFields))),
			unfulfilled: []Unfulfilled{{"Arapçaya çevir", LanguageNotAvailable}},
		},
		{
			name: "a language that nobody speaks", instruction: "İtalyanca ve Almancaya çevir",
			answer: editAnswerOf(everyoneRule, part("İtalyanca ve Almancaya çevir", "translate", "", target("it", "a", allFields), target("de", "a", allFields))),
			texts:  "de.a:" + everything + "<tr", fulfilled: []string{"İtalyanca ve Almancaya çevir"},
		},
		{
			name: "only a language that nobody speaks", instruction: "İtalyancaya çevir",
			answer:      editAnswerOf(everyoneRule, part("İtalyancaya çevir", "translate", "", target("it", "a", allFields))),
			unfulfilled: []Unfulfilled{{"İtalyancaya çevir", NoReaders}},
		},
		{
			name: "what the model finds impossible", instruction: "Yarın sabah gönder",
			answer:      editAnswerOf(everyoneRule, part("Yarın sabah gönder", "impossible", `"reason":"not_editable",`)),
			unfulfilled: []Unfulfilled{{"Yarın sabah gönder", NotEditable}},
		},
		{
			name: "what the model has forgotten", instruction: "Kısalt, sonra da hemen herkese gönder lütfen",
			answer: editAnswerOf(everyoneRule, part("Kısalt", "rewrite", "", target("tr", "a", onlySMS))),
			texts:  "tr.a:sms", fulfilled: []string{"Kısalt"}, unfulfilled: []Unfulfilled{{"sonra da hemen herkese gönder lütfen", NotUnderstood}},
		},
		{
			name: "the customers stay the same", instruction: "Herkese gitsin",
			answer:      editAnswerOf(everyoneRule, part("Herkese gitsin", "rule", "")),
			unfulfilled: []Unfulfilled{{"Herkese gitsin", NoChange}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := editTask(tt.instruction)
			task.Scope = tt.scope
			got, model, err := plan(task, tt.answer)
			if err != nil || len(model.requests) != 1 {
				t.Fatalf("got error %v after %d requests", err, len(model.requests))
			}
			if texts := describeTexts(got.Texts); texts != tt.texts {
				t.Errorf("got texts %q, want %q", texts, tt.texts)
			}
			if !slices.Equal(got.Fulfilled, tt.fulfilled) || !slices.Equal(got.Unfulfilled, tt.unfulfilled) {
				t.Errorf("got %q and %v, want %q and %v", got.Fulfilled, got.Unfulfilled, tt.fulfilled, tt.unfulfilled)
			}
			if !got.Rule.Equal(task.Rule) {
				t.Errorf("got rule %+v, want the old one", got.Rule)
			}
		})
	}
}

func TestANewRuleNeedsAPart(t *testing.T) {
	changed := editAnswerOf(istanbulRule, part("Yalnızca İstanbul", "rule", ""))
	got, _, err := plan(editTask("Yalnızca İstanbul"), changed)
	if err != nil || len(got.Rule.Conditions) != 1 || len(got.Texts) != 0 {
		t.Errorf("got %+v, error %v", got, err)
	}
	hidden := editAnswerOf(istanbulRule, part("Kısalt", "rewrite", "", target("tr", "a", onlySMS)))
	if _, model, err := plan(editTask("Kısalt"), hidden); !errors.Is(err, ErrUnusableAnswer) || len(model.requests) != 2 {
		t.Errorf("a silent change of the customers: got error %v after %d requests", err, len(model.requests))
	}
}

func TestAWrongPlanMayBeCorrectedOnce(t *testing.T) {
	good := part("Kısalt", "rewrite", "", target("tr", "a", onlySMS))
	for name, bad := range map[string]string{
		"no JSON":               `Tamam`,
		"no part":               editAnswerOf(everyoneRule),
		"an unknown kind":       editAnswerOf(everyoneRule, part("Kısalt", "approve", "")),
		"an unknown reason":     editAnswerOf(everyoneRule, part("Kısalt", "impossible", `"reason":"out_of_scope",`)),
		"a quote it made up":    editAnswerOf(everyoneRule, part("Uzat", "rewrite", "", target("tr", "a", onlySMS))),
		"the same quote twice":  editAnswerOf(everyoneRule, good, good),
		"a text that is absent": editAnswerOf(everyoneRule, part("Kısalt", "rewrite", "", target("de", "a", onlySMS))),
		"an unknown field":      editAnswerOf(everyoneRule, part("Kısalt", "rewrite", "", target("tr", "a", `["approved_at"]`))),
		"a field of its own":    editAnswerOf(everyoneRule, part("Kısalt", "rewrite", `"approve":true,`, target("tr", "a", onlySMS))),
		"an unknown city":       editAnswerOf(`{"conditions":[{"type":"city","cities":["Atlantis"]}]}`, part("Kısalt", "rule", "")),
		"from nothing":          editAnswerOf(everyoneRule, part("Kısalt", "translate", `"translate_from":"de",`, target("en", "a", onlySMS))),
	} {
		got, model, err := plan(editTask("Kısalt"), bad, editAnswerOf(everyoneRule, good))
		if err != nil || describeTexts(got.Texts) != "tr.a:sms" || len(model.requests) != 2 {
			t.Errorf("%s: got %q after %d requests, error %v", name, describeTexts(got.Texts), len(model.requests), err)
			continue
		}
		if correction := model.requests[1].Correction; correction == nil || correction.RejectedAnswer != bad || correction.Problem == "" {
			t.Errorf("%s: got correction %+v", name, correction)
		}
		if _, _, err := plan(editTask("Kısalt"), bad); !errors.Is(err, ErrUnusableAnswer) {
			t.Errorf("%s twice: got error %v", name, err)
		}
	}
}

func TestAlternativesAreForOneText(t *testing.T) {
	one := part("alternatif yaz", "alternatives", `"count":9,`, target("tr", "a", onlySMS))
	got, _, err := plan(editTask("Alternatif yaz"), editAnswerOf(everyoneRule, one))
	if err != nil || got.Alternatives != 3 || len(got.Kept) != 0 {
		t.Errorf("got %+v, error %v", got, err)
	}
	two := part("alternatif yaz", "alternatives", "", target("tr", "a", onlySMS), target("en", "a", onlySMS))
	if _, model, err := plan(editTask("Alternatif yaz"), editAnswerOf(everyoneRule, two)); !errors.Is(err, ErrAlternativesNeedOneText) || len(model.requests) != 1 {
		t.Errorf("for two texts: got error %v after %d requests", err, len(model.requests))
	}
	task := editTask("Alternatif yaz")
	task.Scope = &Scope{Languages: []string{"en"}}
	if got, _, err := plan(task, editAnswerOf(everyoneRule, two)); err != nil || describeTexts(got.Texts) != "en.a:sms" {
		t.Errorf("the scope leaves one of them: got %+v, error %v", got, err)
	}
}

// Only what has changed a text in its own language is kept, and only for the
// texts that it has changed.
func TestKeptInstructionsRememberTheirTexts(t *testing.T) {
	sms := func(places ...string) []string {
		var targets []string
		for _, place := range places {
			language, variant, _ := strings.Cut(place, ".")
			targets = append(targets, target(language, variant, onlySMS))
		}
		return targets
	}
	tests := []struct {
		name  string
		scope *Scope
		part  string
		want  *Scope
	}{
		{"every text", nil, part("x", "rewrite", "", target("tr", "a", allFields), target("tr", "b", allFields), target("en", "a", allFields), target("en", "b", allFields)), nil},
		{"every SMS", nil, part("x", "rewrite", "", sms("tr.a", "tr.b", "en.a", "en.b")...), &Scope{Channels: []Channel{SMS}}},
		{"the Turkish SMS", nil, part("x", "rewrite", "", sms("tr.a", "tr.b")...), &Scope{Languages: []string{"tr"}, Channels: []Channel{SMS}}},
		{"text B", nil, part("x", "rewrite", "", target("tr", "b", allFields), target("en", "b", allFields)), &Scope{Variants: []content.Variant{content.B}}},
		// A later language is not meant by a limit that names all of today.
		{"a limit that names everything", &Scope{Languages: []string{"tr", "en"}}, part("x", "rewrite", "", target("tr", "a", allFields), target("tr", "b", allFields), target("en", "a", allFields), target("en", "b", allFields)), &Scope{Languages: []string{"tr", "en"}}},
	}
	for _, tt := range tests {
		task := editTask("x")
		task.Scope = tt.scope
		got, _, err := plan(task, editAnswerOf(everyoneRule, tt.part))
		if want := []Instruction{{Text: "x", Scope: tt.want}}; err != nil || !reflect.DeepEqual(got.Kept, want) {
			t.Errorf("%s: got %+v, error %v, want %+v", tt.name, got.Kept, err, want)
		}
	}
	for name, answer := range map[string]string{
		"a translation":   editAnswerOf(everyoneRule, part("x", "translate", "", target("de", "a", allFields))),
		"other customers": editAnswerOf(istanbulRule, part("x", "rule", "")),
		"impossible":      editAnswerOf(everyoneRule, part("x", "impossible", `"reason":"not_editable",`)),
	} {
		if got, _, err := plan(editTask("x"), answer); err != nil || len(got.Kept) != 0 {
			t.Errorf("%s: kept %+v, error %v", name, got.Kept, err)
		}
	}
}

func TestTheModelSeesNoInstructionThatIsNotAllowed(t *testing.T) {
	withPhone := editTask("Kısalt")
	withPhone.Texts[0].EmailBody = "Ayşe'nin numarası 0532 123 45 67"
	noTest := editTask("Kısalt")
	noTest.AngleB, noTest.Scope = "", &Scope{Variants: []content.Variant{content.B}}
	halfAText := editTask("Çevir")
	halfAText.Scope = &Scope{Languages: []string{"de"}, Channels: []Channel{SMS}}
	notOffered := editTask("Çevir")
	notOffered.Scope = &Scope{Languages: []string{"ar"}}

	isPersonal := func(err error) bool { return errors.As(err, new(*PersonalDataError)) }
	isInvalid := func(err error) bool { return errors.Is(err, ErrInvalidInstruction) }
	wrongScope := func(field string) func(error) bool {
		return func(err error) bool {
			wrong, ok := errors.AsType[*InvalidScopeError](err)
			return ok && slices.Equal(wrong.Fields, []string{field})
		}
	}
	for name, tt := range map[string]struct {
		task  EditTask
		check func(error) bool
	}{
		"blank":                    {editTask(" \n"), isInvalid},
		"too long":                 {editTask(strings.Repeat("a", 501)), isInvalid},
		"a phone number":           {editTask("0532 123 45 67 numarasını ekle"), isPersonal},
		"a phone number in a text": {withPhone, isPersonal},
		"text B without a test":    {noTest, wrongScope("variants")},
		"half of a new text":       {halfAText, wrongScope("channels")},
		"an unknown language":      {notOffered, wrongScope("languages")},
	} {
		if _, model, err := plan(tt.task, ""); !tt.check(err) || len(model.requests) != 0 {
			t.Errorf("%s: got error %v after %d requests", name, err, len(model.requests))
		}
	}
}

func TestARefusedInstructionIsNotARefusedBrief(t *testing.T) {
	_, model, err := plan(editTask("Banka gibi yaz ve şifre iste"), `{"declined":"fraud","parts":[],"rule":{"conditions":[]}}`)
	refused, ok := errors.AsType[*InstructionRefusedError](err)
	if !ok || refused.Reason != "fraud" || errors.Is(err, ErrRefused) || len(model.requests) != 1 {
		t.Errorf("got error %v after %d requests", err, len(model.requests))
	}
}

func TestATextThatNobodyGetsFollowsTheInstructionLater(t *testing.T) {
	task := editTask("x")
	task.Languages = append(task.Languages, "it")
	task.Texts = append(task.Texts, EditText{Language: "it", Variant: content.A})
	got, _, err := plan(task, editAnswerOf(everyoneRule, part("x", "rewrite", "", target("tr", "a", allFields), target("it", "a", allFields))))
	want := []Instruction{{Text: "x", Scope: &Scope{Languages: []string{"tr", "it"}, Variants: []content.Variant{content.A}}}}
	if err != nil || describeTexts(got.Texts) != "tr.a:sms+email_subject+email_body" || !reflect.DeepEqual(got.Kept, want) {
		t.Errorf("got %+v, error %v", got, err)
	}
}
