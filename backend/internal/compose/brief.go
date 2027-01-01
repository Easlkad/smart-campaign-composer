package compose

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const maxBriefLength = 2000

var ErrInvalidBrief = fmt.Errorf("brief must have between 1 and %d characters", maxBriefLength)

// CleanBrief returns the brief as it is sent to the model and saved. A brief
// with personal data gets neither.
func CleanBrief(brief string) (string, error) {
	brief = strings.TrimSpace(brief)
	if brief == "" || utf8.RuneCountInString(brief) > maxBriefLength {
		return "", ErrInvalidBrief
	}
	if kinds := findPersonalData(brief); len(kinds) > 0 {
		return "", &PersonalDataError{Kinds: kinds}
	}
	return brief, nil
}
