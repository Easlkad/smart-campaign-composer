package compose

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"smart-campaign-composer/internal/content"
)

const (
	maxInstructionLength = 500
	// MaxInstructions keeps what a later text has to follow readable.
	MaxInstructions = 10
)

var ErrInvalidInstruction = fmt.Errorf(
	"at most %d instructions are possible, each with 1 to %d characters and a valid scope", MaxInstructions, maxInstructionLength)

// Channel names the fields of a text that belong together.
type Channel string

const (
	SMS   Channel = "sms"
	Email Channel = "email"
)

func (c Channel) known() bool { return c == SMS || c == Email }

// TextFields are the JSON names of the parts of a text.
var TextFields = []string{"sms", "email_subject", "email_body"}

func channelOf(field string) Channel {
	if field == "sms" {
		return SMS
	}
	return Email
}

// Scope limits an instruction to some of the texts. A list that is nil does
// not limit anything, and an empty one is a mistake.
type Scope struct {
	Languages []string          `json:"languages,omitempty"`
	Channels  []Channel         `json:"channels,omitempty"`
	Variants  []content.Variant `json:"variants,omitempty"`
}

func (s *Scope) valid() bool {
	if s == nil {
		return true
	}
	return allValid(s.Languages, content.IsLanguage) &&
		allValid(s.Channels, Channel.known) &&
		allValid(s.Variants, content.Variant.Known)
}

func allValid[T comparable](chosen []T, valid func(T) bool) bool {
	if chosen != nil && len(chosen) == 0 {
		return false
	}
	return !slices.ContainsFunc(chosen, func(value T) bool { return !valid(value) })
}

// covers ignores the channels, because one answer contains all of them.
func (s *Scope) covers(language string, variant content.Variant) bool {
	return s == nil ||
		(s.Languages == nil || slices.Contains(s.Languages, language)) && (s.Variants == nil || slices.Contains(s.Variants, variant))
}

func (s *Scope) allows(channel Channel) bool {
	return s == nil || s.Channels == nil || slices.Contains(s.Channels, channel)
}

// limit returns the fields of the text that may change.
func (s *Scope) limit(target editTarget) []string {
	if !s.covers(target.Language, target.Variant) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(target.Fields), func(field string) bool { return !s.allows(channelOf(field)) })
}

// Instruction is a wish about the texts that a marketer has accepted the result
// of. Texts that are written later have to follow it too.
type Instruction struct {
	Text  string `json:"text"`
	Scope *Scope `json:"scope"`
}

// WrittenInstruction is an Instruction for one text. Channels is empty when it
// is about the SMS and the email.
type WrittenInstruction struct {
	Text     string    `json:"text"`
	Channels []Channel `json:"channels,omitempty"`
}

// selectInstructions leaves out what is about other texts. "Shorten it" for the
// Turkish SMS must not shorten the English one.
func selectInstructions(all []Instruction, language string, variant content.Variant) []WrittenInstruction {
	var selected []WrittenInstruction
	for _, instruction := range all {
		if !instruction.Scope.covers(language, variant) {
			continue
		}
		written := WrittenInstruction{Text: instruction.Text}
		if instruction.Scope != nil {
			written.Channels = instruction.Scope.Channels
		}
		selected = append(selected, written)
	}
	return selected
}

// checkInstructions runs before the model sees them. They come from the browser.
func checkInstructions(instructions []Instruction) error {
	if len(instructions) > MaxInstructions {
		return ErrInvalidInstruction
	}
	for _, instruction := range instructions {
		if strings.TrimSpace(instruction.Text) == "" || utf8.RuneCountInString(instruction.Text) > maxInstructionLength || !instruction.Scope.valid() {
			return ErrInvalidInstruction
		}
		if kinds := findPersonalData(instruction.Text); len(kinds) > 0 {
			return &PersonalDataError{Kinds: kinds}
		}
	}
	return nil
}
