package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

// EditTask is a saved campaign together with what somebody wants to change.
type EditTask struct {
	Instruction string
	// Scope is nil when the whole campaign may change.
	Scope        *Scope
	Brief        string
	Rule         segment.Rule
	MainLanguage string
	Languages    []string
	// AngleB is empty without an A/B test.
	AngleB content.Angle
	Texts  []EditText
	// Instructions are those that the texts already follow.
	Instructions []Instruction
}

// EditText is a text that the campaign already has.
type EditText struct {
	Language string          `json:"language"`
	Variant  content.Variant `json:"variant"`
	content.Content
}

// EditRequest is everything the model may know. It never contains customer data.
type EditRequest struct {
	EditTask
	// Available are the languages that a text may be translated into.
	Available  []string
	Vocabulary segment.Vocabulary
	Correction *Correction
}

// EditModel returns its answer as unverified JSON, in the shape of editAnswer.
type EditModel interface {
	PlanEdit(ctx context.Context, request EditRequest) ([]byte, error)
}

// EditPlan says what an edit will change, before any text is written.
type EditPlan struct {
	Rule      segment.Rule `json:"rule"`
	Languages []string     `json:"languages"`
	// Texts are the only ones that may change, and only in their fields.
	Texts []PlannedText `json:"texts"`
	// Alternatives is how many versions of the only text are wanted, or 1.
	Alternatives int           `json:"alternatives"`
	Fulfilled    []string      `json:"fulfilled"`
	Unfulfilled  []Unfulfilled `json:"unfulfilled"`
	// Kept are the instructions that later texts have to follow too.
	Kept []Instruction `json:"-"`
}

type PlannedText struct {
	Language string          `json:"language"`
	Variant  content.Variant `json:"variant"`
	Fields   []string        `json:"fields"`
	// TranslatedFrom is the language of the source, or nil.
	TranslatedFrom *string `json:"translated_from"`
	// Wishes are the parts of the instruction that are about this text.
	Wishes []WrittenInstruction `json:"-"`
}

// Unfulfilled is a part of an instruction that the plan does not carry out.
type Unfulfilled struct {
	Quote  string            `json:"quote"`
	Reason UnfulfilledReason `json:"reason"`
}

type UnfulfilledReason string

const (
	NoReason             UnfulfilledReason = "none"
	UnknownValue         UnfulfilledReason = "unknown_value"
	NotSelectable        UnfulfilledReason = "not_selectable"
	LanguageNotAvailable UnfulfilledReason = "language_not_available"
	NotEditable          UnfulfilledReason = "not_editable"
	NoInstruction        UnfulfilledReason = "instruction"
	// The backend finds these itself.
	OutOfScope    UnfulfilledReason = "out_of_scope"
	NoChange      UnfulfilledReason = "no_change"
	NoReaders     UnfulfilledReason = "no_readers"
	NotUnderstood UnfulfilledReason = "not_understood"
)

// ReportableReasons are the ones that the model may give.
var ReportableReasons = []UnfulfilledReason{UnknownValue, NotSelectable, LanguageNotAvailable, NotEditable, NoInstruction}

var ErrAlternativesNeedOneText = errors.New("alternatives are possible for one text at a time")

// InvalidScopeError names the lists of a scope that do not fit the campaign.
type InvalidScopeError struct{ Fields []string }

func (e *InvalidScopeError) Error() string {
	return "the scope does not fit the campaign: " + strings.Join(e.Fields, ", ")
}

// InstructionRefusedError is not an ErrRefused: the campaign itself stays as
// harmless as it was, and must not be closed.
type InstructionRefusedError struct{ Reason DeclineReason }

func (e *InstructionRefusedError) Error() string {
	return "the model declined to follow the instruction: " + string(e.Reason)
}

// EditStore knows the customers that an edit is for.
type EditStore interface {
	VocabularySource
	HasReaders(ctx context.Context, rule segment.Rule, readers content.Readers) (bool, error)
}

// EditPlanner turns an instruction into a plan.
type EditPlanner struct {
	model   EditModel
	store   EditStore
	offered content.Languages
}

func NewEditPlanner(model EditModel, store EditStore, offered content.Languages) *EditPlanner {
	return &EditPlanner{model: model, store: store, offered: offered}
}

// Plan gives the model one chance to correct an answer that fails verification.
func (p *EditPlanner) Plan(ctx context.Context, task EditTask) (EditPlan, error) {
	task.Instruction = oneLine(task.Instruction)
	if err := p.check(task); err != nil {
		return EditPlan{}, err
	}
	vocabulary, err := p.store.Vocabulary(ctx)
	if err != nil {
		return EditPlan{}, err
	}
	available := slices.Clone(task.Languages)
	for _, language := range p.offered {
		if !slices.Contains(available, language) {
			available = append(available, language)
		}
	}

	request := EditRequest{EditTask: task, Available: available, Vocabulary: vocabulary}
	var problem error
	for range maxAttempts {
		answer, err := p.model.PlanEdit(ctx, request)
		if err != nil {
			return EditPlan{}, fmt.Errorf("plan edit: %w", asInstructionRefused(err))
		}
		decoded, err := decodeEdit(answer, task.Instruction, vocabulary)
		if refused, ok := errors.AsType[*InstructionRefusedError](err); ok {
			return EditPlan{}, refused
		}
		if err == nil {
			unread, failure := p.findUnread(ctx, task, available, decoded)
			if failure != nil {
				return EditPlan{}, failure
			}
			var plan EditPlan
			plan, err = resolveEdit(task, available, unread, decoded)
			if err == nil || errors.Is(err, ErrAlternativesNeedOneText) {
				return plan, err
			}
		}
		problem = err
		request.Correction = &Correction{RejectedAnswer: string(answer), Problem: problem.Error()}
	}
	return EditPlan{}, fmt.Errorf("%w: %w", ErrUnusableAnswer, problem)
}

// findUnread returns the languages whose text nobody would get after the edit. A
// call to the model for such a text would be wasted.
func (p *EditPlanner) findUnread(ctx context.Context, task EditTask, available []string, answer editAnswer) ([]string, error) {
	rule := task.Rule
	if task.Scope == nil {
		rule = *answer.Rule
	}
	languages := slices.Clone(task.Languages)
	var targets []string
	for _, part := range answer.Parts {
		for _, target := range part.Texts {
			if part.Kind == Translate && slices.Contains(available, target.Language) && !slices.Contains(languages, target.Language) {
				languages = append(languages, target.Language)
			}
			if !slices.Contains(targets, target.Language) {
				targets = append(targets, target.Language)
			}
		}
	}
	var unread []string
	for _, language := range targets {
		if !slices.Contains(languages, language) {
			continue // Not possible anyway, which the plan reports.
		}
		found, err := p.store.HasReaders(ctx, rule, content.Readers{Language: language, MainLanguage: task.MainLanguage, Languages: languages})
		if err != nil {
			return nil, err
		}
		if !found {
			unread = append(unread, language)
		}
	}
	return unread, nil
}

// check runs before the model sees anything.
func (p *EditPlanner) check(task EditTask) error {
	if task.Instruction == "" || utf8.RuneCountInString(task.Instruction) > maxInstructionLength {
		return ErrInvalidInstruction
	}
	if kinds := findPersonalData(task.Instruction); len(kinds) > 0 {
		return &PersonalDataError{Kinds: kinds}
	}
	if _, err := CleanBrief(task.Brief); err != nil {
		return err
	}
	for _, text := range task.Texts {
		if kinds := findPersonalData(strings.Join([]string{text.SMS, text.EmailSubject, text.EmailBody}, "\n")); len(kinds) > 0 {
			return &PersonalDataError{Kinds: kinds, InOriginal: true}
		}
	}
	return p.checkScope(task)
}

func (p *EditPlanner) checkScope(task EditTask) error {
	if task.Scope == nil {
		return nil
	}
	isPossible := func(language string) bool {
		return slices.Contains(task.Languages, language) || slices.Contains(p.offered, language)
	}
	hasText := func(language string) bool {
		return slices.ContainsFunc(task.Texts, func(text EditText) bool { return text.Language == language })
	}
	var fields []string
	if !allValid(task.Scope.Languages, isPossible) {
		fields = append(fields, "languages")
	}
	// A new text with only one of the channels would stay incomplete.
	if !allValid(task.Scope.Channels, Channel.known) || task.Scope.Channels != nil && !allValid(task.Scope.Languages, hasText) {
		fields = append(fields, "channels")
	}
	if !allValid(task.Scope.Variants, content.Variant.Known) || task.AngleB == "" && slices.Contains(task.Scope.Variants, content.B) {
		fields = append(fields, "variants")
	}
	if len(fields) > 0 {
		return &InvalidScopeError{Fields: fields}
	}
	return nil
}

// editAnswer is what the model says about an instruction.
type editAnswer struct {
	Declined DeclineReason `json:"declined"`
	Parts    []editPart    `json:"parts"`
	Rule     *segment.Rule `json:"rule"`
}

// editPart is a piece of the instruction, and what to do about it.
type editPart struct {
	Quote string   `json:"quote"`
	Kind  PartKind `json:"kind"`
	// Reason is only for an Impossible part.
	Reason UnfulfilledReason `json:"reason"`
	Texts  []editTarget      `json:"texts"`
	// From is the source of a translation, or empty for the main language.
	From string `json:"translate_from"`
	// Count is the number of alternatives.
	Count int `json:"count"`
}

type editTarget struct {
	Language string          `json:"language"`
	Variant  content.Variant `json:"variant"`
	Fields   []string        `json:"fields"`
}

type PartKind string

const (
	ChangeRule        PartKind = "rule"
	Rewrite           PartKind = "rewrite"
	Translate         PartKind = "translate"
	WriteAlternatives PartKind = "alternatives"
	Impossible        PartKind = "impossible"
)

var PartKinds = []PartKind{ChangeRule, Rewrite, Translate, WriteAlternatives, Impossible}

func decodeEdit(answer []byte, instruction string, vocabulary segment.Vocabulary) (editAnswer, error) {
	decoder := json.NewDecoder(bytes.NewReader(answer))
	decoder.DisallowUnknownFields()

	var decoded editAnswer
	if err := decoder.Decode(&decoded); err != nil {
		return editAnswer{}, fmt.Errorf("decode answer: %w", err)
	}
	if !decoded.Declined.isKnown() {
		return editAnswer{}, errors.New("declined: unknown reason")
	}
	if !decoded.Declined.isText() {
		return editAnswer{}, &InstructionRefusedError{Reason: decoded.Declined}
	}
	if decoded.Rule == nil || len(decoded.Parts) == 0 {
		return editAnswer{}, errors.New("rule and at least one part are required")
	}
	rule := decoded.Rule.WithKnownSpelling(vocabulary)
	if err := rule.Validate(vocabulary); err != nil {
		return editAnswer{}, err
	}
	decoded.Rule = &rule
	for i, part := range decoded.Parts {
		if err := part.check(); err != nil {
			return editAnswer{}, fmt.Errorf("parts[%d]: %w", i, err)
		}
	}
	forgotten, err := findForgotten(instruction, decoded.Parts)
	if err != nil {
		return editAnswer{}, err
	}
	for _, quote := range forgotten {
		decoded.Parts = append(decoded.Parts, editPart{Quote: quote, Kind: Impossible, Reason: NotUnderstood})
	}
	return decoded, nil
}

func (p editPart) check() error {
	if !slices.Contains(PartKinds, p.Kind) {
		return fmt.Errorf("kind: unknown value %q", p.Kind)
	}
	if p.Kind == Impossible && !slices.Contains(ReportableReasons, p.Reason) {
		return fmt.Errorf("reason: unknown value %q", p.Reason)
	}
	if p.Kind == ChangeRule || p.Kind == Impossible {
		return nil
	}
	if len(p.Texts) == 0 {
		return errors.New("texts: at least one is required")
	}
	for _, target := range p.Texts {
		if !content.IsLanguage(target.Language) || !target.Variant.Known() {
			return errors.New("texts: unknown language or variant")
		}
		if len(target.Fields) == 0 || slices.ContainsFunc(target.Fields, func(field string) bool { return !slices.Contains(TextFields, field) }) {
			return fmt.Errorf("texts: fields must be some of: %s", strings.Join(TextFields, ", "))
		}
	}
	return nil
}
