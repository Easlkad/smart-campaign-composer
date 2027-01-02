package compose

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"smart-campaign-composer/internal/turkish"
)

// fewWords is how many words in a row may be in no part, such as "and please".
const fewWords = 2

// findForgotten returns what no part of the plan is about, so that nothing of an
// instruction disappears silently. Every quote must be in the instruction, and
// no two of them may be about the same words.
func findForgotten(instruction string, parts []editPart) ([]string, error) {
	letters := []rune(instruction)
	comparable := []rune(turkish.ToUpper(instruction))
	quoted := make([]bool, len(letters))
	for i, part := range parts {
		quote := []rune(turkish.ToUpper(oneLine(part.Quote)))
		start := findUnquoted(comparable, quote, quoted)
		if start < 0 {
			return nil, fmt.Errorf("parts[%d]: quote must be copied from the instruction, and not be a part of another quote", i)
		}
		for place := range quote {
			quoted[start+place] = true
		}
	}

	var forgotten []string
	start := 0
	for end := 0; end <= len(letters); end++ {
		if end < len(letters) && !quoted[end] {
			continue
		}
		rest := strings.TrimFunc(string(letters[start:end]), isNoLetter)
		if len(strings.FieldsFunc(rest, isNoLetter)) > fewWords {
			forgotten = append(forgotten, rest)
		}
		start = end + 1
	}
	return forgotten, nil
}

func findUnquoted(text, quote []rune, quoted []bool) int {
	if len(quote) == 0 {
		return -1
	}
	for start := 0; start+len(quote) <= len(text); start++ {
		end := start + len(quote)
		if slices.Equal(text[start:end], quote) && !slices.Contains(quoted[start:end], true) {
			return start
		}
	}
	return -1
}

func isNoLetter(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }
