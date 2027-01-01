package compose

import (
	"encoding/json"
	"slices"
	"strings"

	"smart-campaign-composer/internal/content"
)

// partialAnswer reads the fields of a JSON answer that is still arriving.
type partialAnswer struct {
	longest  content.Recipient
	received []byte
	reported content.Content
}

// add returns what the new piece adds to each field. It returns nothing while
// the answer ends at a place that cannot be read yet, such as half an escape
// sequence. The next piece then brings that text along.
func (a *partialAnswer) add(piece string) []ContentProgress {
	a.received = append(a.received, piece...)
	current, ok := readUnfinished(a.received)
	if !ok {
		return nil
	}

	var progress []ContentProgress
	reported := a.reported.Fields()
	for i, field := range current.Fields() {
		added, continues := strings.CutPrefix(field.Text, reported[i].Text)
		if !continues || added == "" {
			continue
		}
		progress = append(progress, ContentProgress{
			Field:  field.Name,
			Text:   added,
			Length: content.LengthSoFar(field.Text, a.longest),
			Limit:  field.Limit,
		})
	}
	a.reported = current
	return progress
}

// readUnfinished closes the open string and object, then decodes the result.
// Decoding from the start each time is cheap, because answers are short, and
// it leaves every JSON rule to the standard library.
func readUnfinished(received []byte) (content.Content, bool) {
	for _, ending := range []string{"", "}", `"}`} {
		var decoded contentAnswer
		if json.Unmarshal(slices.Concat(received, []byte(ending)), &decoded) == nil {
			if !decoded.Declined.isText() {
				return content.Content{}, false // Whatever follows is not for customers.
			}
			decoded.SMS = withoutHalfCharacter(decoded.SMS)
			decoded.EmailSubject = withoutHalfCharacter(decoded.EmailSubject)
			decoded.EmailBody = withoutHalfCharacter(decoded.EmailBody)
			return decoded.Content, true
		}
	}
	return content.Content{}, false
}

// withoutHalfCharacter drops the placeholder that the decoder writes when an
// emoji, which takes two escape sequences, has only received its first one.
func withoutHalfCharacter(text string) string {
	return strings.TrimSuffix(text, "\uFFFD")
}
