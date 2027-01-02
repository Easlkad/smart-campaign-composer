package compose

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"smart-campaign-composer/internal/content"
)

const (
	fewestAlternatives = 2
	mostAlternatives   = 3
)

type textPlace struct {
	language string
	variant  content.Variant
}

// resolver decides what of an answer is carried out. The model only suggests: a
// text outside the scope cannot change, whatever it says.
type resolver struct {
	task      EditTask
	available []string
	// unread are the languages whose text nobody would get.
	unread []string
	plan   EditPlan
	// planned keeps one entry for each text, also when several parts change it.
	planned map[textPlace]*PlannedText
}

func resolveEdit(task EditTask, available, unread []string, answer editAnswer) (EditPlan, error) {
	r := &resolver{task: task, available: available, unread: unread, planned: map[textPlace]*PlannedText{}, plan: EditPlan{
		Rule: task.Rule, Languages: slices.Clone(task.Languages), Texts: []PlannedText{}, Alternatives: 1,
		Fulfilled: []string{}, Unfulfilled: []Unfulfilled{},
	}}
	ruleParts := 0
	reasons := make([]UnfulfilledReason, len(answer.Parts))
	// Translations come first, because another part may be about their result.
	for _, kind := range []PartKind{Translate, ChangeRule, Rewrite, WriteAlternatives, Impossible} {
		for i, part := range answer.Parts {
			if part.Kind != kind {
				continue
			}
			if kind == ChangeRule {
				ruleParts++
			}
			var err error
			if reasons[i], err = r.resolve(part, answer); err != nil {
				return EditPlan{}, fmt.Errorf("parts[%d].%w", i, err)
			}
		}
	}
	if ruleParts == 0 && !answer.Rule.Equal(task.Rule) {
		return EditPlan{}, errors.New("rule: differs from the current one, but no part has the kind rule")
	}
	for i, part := range answer.Parts {
		if reasons[i] != "" {
			r.plan.Unfulfilled = append(r.plan.Unfulfilled, Unfulfilled{Quote: part.Quote, Reason: reasons[i]})
		} else {
			r.plan.Fulfilled = append(r.plan.Fulfilled, part.Quote)
		}
	}
	return r.finish()
}

// resolve returns why the part is not carried out, or nothing.
func (r *resolver) resolve(part editPart, answer editAnswer) (UnfulfilledReason, error) {
	switch part.Kind {
	case ChangeRule:
		if r.task.Scope != nil {
			return OutOfScope, nil
		}
		if answer.Rule.Equal(r.task.Rule) {
			return NoChange, nil
		}
		r.plan.Rule = *answer.Rule
		return "", nil
	case Translate:
		return r.translate(part)
	case Rewrite:
		return r.rewrite(part)
	case WriteAlternatives:
		r.plan.Alternatives = min(max(cmp.Or(part.Count, mostAlternatives), fewestAlternatives), mostAlternatives)
		reason, err := r.rewrite(part)
		if reason != "" {
			r.plan.Alternatives = 1
		}
		return reason, err
	default:
		return part.Reason, nil
	}
}

func (r *resolver) translate(part editPart) (UnfulfilledReason, error) {
	source := cmp.Or(part.From, r.task.MainLanguage)
	reason, done := OutOfScope, false
	for _, target := range part.Texts {
		if target.Language == source || !r.hasText(textPlace{source, target.Variant}) {
			return "", fmt.Errorf("texts: %s cannot be translated from %s %s", target.Language, source, target.Variant)
		}
		if !slices.Contains(r.available, target.Language) {
			reason = LanguageNotAvailable
			continue
		}
		fields := r.task.Scope.limit(target)
		if !r.hasText(textPlace{target.Language, target.Variant}) {
			if len(fields) > 0 && r.task.Scope.allows(SMS) && r.task.Scope.allows(Email) {
				fields = TextFields // Half of a new text would be of no use.
			} else {
				fields = nil
			}
		}
		if len(fields) == 0 {
			continue
		}
		if slices.Contains(r.unread, target.Language) {
			reason = NoReaders
			continue
		}
		planned := r.add(target, fields, part)
		planned.TranslatedFrom = &source
		if !slices.Contains(r.plan.Languages, target.Language) {
			r.plan.Languages = append(r.plan.Languages, target.Language)
		}
		done = true
	}
	if done {
		return "", nil
	}
	return reason, nil
}

func (r *resolver) rewrite(part editPart) (UnfulfilledReason, error) {
	// A text that nobody would get is not written now, but when it is needed one
	// day it has to follow the instruction like the others.
	wanted, done := []editTarget{}, false
	for _, target := range part.Texts {
		place := textPlace{target.Language, target.Variant}
		if !r.hasText(place) && r.planned[place] == nil {
			return "", fmt.Errorf("texts: the campaign has no text %s %s", target.Language, target.Variant)
		}
		if target.Fields = r.task.Scope.limit(target); len(target.Fields) > 0 {
			wanted = append(wanted, target)
			if !slices.Contains(r.unread, target.Language) {
				r.add(target, target.Fields, part)
				done = true
			}
		}
	}
	if len(wanted) == 0 {
		return OutOfScope, nil
	}
	if !done {
		return NoReaders, nil
	}
	if part.Kind == Rewrite {
		r.plan.Kept = append(r.plan.Kept, Instruction{Text: part.Quote, Scope: r.narrow(wanted)})
	}
	return "", nil
}

func (r *resolver) add(target editTarget, fields []string, part editPart) *PlannedText {
	place := textPlace{target.Language, target.Variant}
	planned := r.planned[place]
	if planned == nil {
		planned = &PlannedText{Language: target.Language, Variant: target.Variant}
		r.planned[place] = planned
	}
	all := append(slices.Clone(planned.Fields), fields...)
	planned.Fields = slices.DeleteFunc(slices.Clone(TextFields), func(field string) bool { return !slices.Contains(all, field) })
	if part.Kind == Rewrite {
		planned.Wishes = append(planned.Wishes, WrittenInstruction{Text: part.Quote, Channels: channelsOf(fields)})
	}
	return planned
}

// narrow remembers which texts an instruction was about. Without that, a wish
// for the Turkish SMS would change the English one the next time it is written.
// A limit that the person has set always stays.
func (r *resolver) narrow(wanted []editTarget) *Scope {
	var languages []string
	var variants []content.Variant
	var fields []string
	for _, target := range wanted {
		languages, variants, fields = append(languages, target.Language), append(variants, target.Variant), append(fields, target.Fields...)
	}
	allVariants := []content.Variant{content.A}
	if r.task.AngleB != "" {
		allVariants = append(allVariants, content.B)
	}
	set := Scope{}
	if r.task.Scope != nil {
		set = *r.task.Scope
	}
	scope := Scope{
		Languages: narrowTo(set.Languages, r.plan.Languages, languages),
		Variants:  narrowTo(set.Variants, allVariants, variants),
		Channels:  channelsOf(fields),
	}
	if scope.Channels == nil {
		scope.Channels = set.Channels
	}
	if scope.Languages == nil && scope.Variants == nil && scope.Channels == nil {
		return nil
	}
	return &scope
}

// narrowTo returns nil, which is no limit, when all of them have changed.
func narrowTo[T comparable](set, all, changed []T) []T {
	left := slices.DeleteFunc(slices.Clone(all), func(value T) bool { return !slices.Contains(changed, value) })
	if set == nil && len(left) == len(all) {
		return nil
	}
	return left
}

// channelsOf returns nil when the fields are of both channels.
func channelsOf(fields []string) []Channel {
	sms := slices.Contains(fields, "sms")
	email := slices.ContainsFunc(fields, func(field string) bool { return channelOf(field) == Email })
	switch {
	case sms && !email:
		return []Channel{SMS}
	case email && !sms:
		return []Channel{Email}
	default:
		return nil
	}
}

func (r *resolver) finish() (EditPlan, error) {
	for _, language := range r.plan.Languages {
		for _, variant := range []content.Variant{content.A, content.B} {
			if planned := r.planned[textPlace{language, variant}]; planned != nil {
				r.plan.Texts = append(r.plan.Texts, *planned)
			}
		}
	}
	if r.plan.Alternatives > 1 && len(r.plan.Texts) != 1 {
		return EditPlan{}, ErrAlternativesNeedOneText
	}
	return r.plan, nil
}

func (r *resolver) hasText(place textPlace) bool {
	return slices.ContainsFunc(r.task.Texts, func(text EditText) bool {
		return text.Language == place.language && text.Variant == place.variant
	})
}
