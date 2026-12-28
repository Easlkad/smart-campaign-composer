// Package content defines what a campaign says on each channel and the
// limits that the text must respect.
package content

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"smart-campaign-composer/internal/validation"
)

// Limits are counted in characters, after personalization.
const (
	MaxSMSLength          = 160
	MaxEmailSubjectLength = 80
	MaxEmailBodyLength    = 5000
)

// Content is the text of a campaign. Every field may contain variables,
// such as {{first_name}}.
type Content struct {
	SMS          string `json:"sms"`
	EmailSubject string `json:"email_subject"`
	EmailBody    string `json:"email_body"`
}

// Validate returns a *validation.Error when the content must not be sent.
// It fills in the longest values of the audience, because a text that fits
// for "Can" may be too long for "Muhammed Abdurrahman".
func (c Content) Validate(longest Recipient) error {
	var problems validation.Problems
	checkText(&problems, "sms", c.SMS, MaxSMSLength, longest)
	checkText(&problems, "email_subject", c.EmailSubject, MaxEmailSubjectLength, longest)
	checkText(&problems, "email_body", c.EmailBody, MaxEmailBodyLength, longest)

	// A line break could add extra headers to the email.
	if strings.ContainsFunc(c.EmailSubject, unicode.IsControl) {
		problems.Add("email_subject", "must be a single line")
	}
	return problems.Err()
}

func checkText(problems *validation.Problems, path, text string, limit int, longest Recipient) {
	if strings.TrimSpace(text) == "" {
		problems.Add(path, "must not be empty")
		return
	}
	checkVariables(problems, path, text)

	length := utf8.RuneCountInString(Render(text, longest))
	if length > limit {
		problems.Add(path, "has %d characters with the longest customer values, the limit is %d", length, limit)
	}
}
