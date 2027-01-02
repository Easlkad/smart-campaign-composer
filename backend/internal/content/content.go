// Package content defines what a campaign says on each channel and the
// limits that the text must respect.
package content

import (
	"strconv"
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

// Codes of the problems that Validate finds.
const (
	codeEmpty           = "empty"
	codeTooLong         = "too_long" // The value is the number of extra characters.
	codeLineBreak       = "line_break"
	codeUnknownVariable = "unknown_variable" // The value is the name.
	codeBrokenVariable  = "broken_variable"
)

// Content is the text of a campaign. Every field may contain variables,
// such as {{first_name}}.
type Content struct {
	SMS          string `json:"sms"`
	EmailSubject string `json:"email_subject"`
	EmailBody    string `json:"email_body"`
}

// Field is one text of the content together with its limit.
type Field struct {
	Name  string
	Text  string
	Limit int
}

// Fields lists the texts under their JSON names.
func (c Content) Fields() []Field {
	return []Field{
		{Name: "sms", Text: c.SMS, Limit: MaxSMSLength},
		{Name: "email_subject", Text: c.EmailSubject, Limit: MaxEmailSubjectLength},
		{Name: "email_body", Text: c.EmailBody, Limit: MaxEmailBodyLength},
	}
}

// Validate returns a *validation.Error when the content must not be sent.
// It fills in the longest values of the customers, because a text that fits
// for "Can" may be too long for "Muhammed Abdurrahman".
func (c Content) Validate(longest Recipient, trusted Sites) error {
	var problems validation.Problems
	for _, field := range c.Fields() {
		checkField(&problems, field, longest)
		trusted.check(&problems, field.Name, field.Text)
	}

	// A line break could add extra headers to the email.
	if strings.ContainsFunc(c.EmailSubject, unicode.IsControl) {
		problems.AddCoded("email_subject", codeLineBreak, "", "must be a single line")
	}
	return problems.Err()
}

// IsTooLongWith reports whether the values of this customer make a field too
// long. A text without variables has the same length for everybody.
func (c Content) IsTooLongWith(customer Recipient) bool {
	for _, field := range c.Fields() {
		if variable.MatchString(field.Text) && Length(field.Text, customer) > field.Limit {
			return true
		}
	}
	return false
}

func checkField(problems *validation.Problems, field Field, longest Recipient) {
	if strings.TrimSpace(field.Text) == "" {
		problems.AddCoded(field.Name, codeEmpty, "", "must not be empty")
		return
	}
	checkVariables(problems, field.Name, field.Text)

	if length := Length(field.Text, longest); length > field.Limit {
		problems.AddCoded(field.Name, codeTooLong, strconv.Itoa(length-field.Limit),
			"has %d characters with the longest customer values, the limit is %d", length, field.Limit)
	}
}

// Length counts the characters that the recipient would receive.
func Length(text string, recipient Recipient) int {
	return utf8.RuneCountInString(Render(text, recipient))
}

// LengthSoFar measures a text that is still being written. It skips a
// variable without its closing braces, so that the count does not jump.
func LengthSoFar(text string, recipient Recipient) int {
	start := strings.LastIndex(text, "{{")
	if start >= 0 && !strings.Contains(text[start:], "}}") {
		text = text[:start]
	}
	return Length(text, recipient)
}
