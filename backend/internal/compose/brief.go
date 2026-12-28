package compose

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const maxBriefLength = 2000

var ErrInvalidBrief = fmt.Errorf("brief must have between 1 and %d characters", maxBriefLength)

// CleanBrief returns the brief as it is sent to the model and saved.
func CleanBrief(brief string) (string, error) {
	brief = strings.TrimSpace(brief)
	if brief == "" || utf8.RuneCountInString(brief) > maxBriefLength {
		return "", ErrInvalidBrief
	}
	return brief, nil
}
