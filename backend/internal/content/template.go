package content

import (
	"regexp"
	"strings"

	"smart-campaign-composer/internal/validation"
)

var variable = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)

// Recipient holds the customer values that a text may use.
type Recipient struct {
	FirstName string
	LastName  string
	City      string
}

// VariableNames lists the names that may stand between {{ and }}.
var VariableNames = []string{"first_name", "last_name", "city"}

func (r Recipient) value(name string) (string, bool) {
	switch name {
	case "first_name":
		return r.FirstName, true
	case "last_name":
		return r.LastName, true
	case "city":
		return r.City, true
	default:
		return "", false
	}
}

// Render fills in the variables of a validated text. Values are inserted
// once, so braces inside a customer's name are never treated as a variable.
func Render(text string, recipient Recipient) string {
	return variable.ReplaceAllStringFunc(text, func(match string) string {
		value, known := recipient.value(variable.FindStringSubmatch(match)[1])
		if !known {
			return match
		}
		return value
	})
}

// For returns the texts that one customer receives.
func (c Content) For(recipient Recipient) Content {
	return Content{
		SMS:          Render(c.SMS, recipient),
		EmailSubject: Render(c.EmailSubject, recipient),
		EmailBody:    Render(c.EmailBody, recipient),
	}
}

func checkVariables(problems *validation.Problems, path, text string) {
	for _, match := range variable.FindAllStringSubmatch(text, -1) {
		if _, known := (Recipient{}).value(match[1]); !known {
			problems.AddCoded(path, codeUnknownVariable, match[1],
				"unknown variable %q, use one of: %s", match[1], strings.Join(VariableNames, ", "))
		}
	}

	rest := variable.ReplaceAllString(text, "")
	if strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
		problems.AddCoded(path, codeBrokenVariable, "", "has a variable with missing braces")
	}
}
