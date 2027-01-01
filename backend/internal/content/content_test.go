package content

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"smart-campaign-composer/internal/validation"
)

var longest = Recipient{FirstName: "Muhammed Abdurrahman", LastName: "Yıldırım", City: "Diyarbakır"}

func validContent() Content {
	return Content{
		SMS:          "Merhaba {{first_name}}, sepetin seni bekliyor!",
		EmailSubject: "{{first_name}}, sepetini unutma",
		EmailBody:    "Merhaba {{first_name}} {{last_name}},\n\n{{city}} için kargo bedava.",
	}
}

func TestValidContentIsAccepted(t *testing.T) {
	if err := validContent().Validate(longest, nil); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestLimitsAreCheckedAfterPersonalization(t *testing.T) {
	filler := strings.Repeat("ş", MaxSMSLength-len("Muhammed Abdurrahman"))

	fits := validContent()
	fits.SMS = "{{first_name}}" + filler
	if err := fits.Validate(longest, nil); err != nil {
		t.Errorf("text of exactly %d characters was rejected: %v", MaxSMSLength, err)
	}

	tooLong := validContent()
	tooLong.SMS = fits.SMS + "!"
	assertProblems(t, tooLong.Validate(longest, nil), "sms")
	if err := tooLong.Validate(Recipient{FirstName: "Can"}, nil); err != nil {
		t.Errorf("text should fit for a short name: %v", err)
	}
}

func TestInvalidContentIsRejected(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Content)
		want   []string
	}{
		{"blank sms", func(c *Content) { c.SMS = "  \n" }, []string{"sms"}},
		{"long subject", func(c *Content) { c.EmailSubject = strings.Repeat("a", 81) }, []string{"email_subject"}},
		{"long body", func(c *Content) { c.EmailBody = strings.Repeat("a", 5001) }, []string{"email_body"}},
		{"subject with a header", func(c *Content) { c.EmailSubject = "Selam\r\nBcc: x@example.com" }, []string{"email_subject"}},
		{"unknown variable", func(c *Content) { c.SMS = "Selam {{phone}}" }, []string{"sms"}},
		{"empty variable", func(c *Content) { c.SMS = "Selam {{}}" }, []string{"sms"}},
		{"unclosed variable", func(c *Content) { c.SMS = "Selam {{first_name}" }, []string{"sms"}},
		{"several fields", func(c *Content) { c.SMS, c.EmailBody = "", "{{x}}" }, []string{"sms", "email_body"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := validContent()
			tt.change(&content)
			assertProblems(t, content.Validate(longest, nil), tt.want...)
		})
	}
}

func TestRender(t *testing.T) {
	tests := []struct {
		name, text string
		recipient  Recipient
		want       string
	}{
		{"every variable", "{{first_name}} {{last_name}}, {{city}}", Recipient{"Ayşe", "Işık", "İzmir"}, "Ayşe Işık, İzmir"},
		{"spaces inside braces", "Selam {{ first_name }}!", Recipient{FirstName: "Ayşe"}, "Selam Ayşe!"},
		{"braces inside a value", "{{first_name}}", Recipient{FirstName: "{{city}}", City: "İzmir"}, "{{city}}"},
		{"no variables", "%30 indirim", Recipient{}, "%30 indirim"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Render(tt.text, tt.recipient); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Validation and rendering must agree on which variables exist.
func TestEveryVariableNameHasAValue(t *testing.T) {
	for _, name := range VariableNames {
		if value, known := longest.value(name); !known || value == "" {
			t.Errorf("variable %q has no value", name)
		}
	}
}

func assertProblems(t *testing.T, err error, want ...string) {
	t.Helper()
	var validationError *validation.Error
	if !errors.As(err, &validationError) {
		t.Fatalf("got error %v, want a validation.Error", err)
	}
	var got []string
	for _, problem := range validationError.Problems {
		got = append(got, problem.Path)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got problems %v, want %v: %v", got, want, err)
	}
}

func TestLengthSoFarSkipsAnUnfinishedVariable(t *testing.T) {
	recipient := Recipient{FirstName: "Can"}
	for text, want := range map[string]int{
		"Merhaba ":               8,
		"Merhaba {{first_na":     8,
		"Merhaba {{first_name}":  8,
		"Merhaba {{first_name}}": 11,
	} {
		if got := LengthSoFar(text, recipient); got != want {
			t.Errorf("%q: got %d, want %d", text, got, want)
		}
	}
}
