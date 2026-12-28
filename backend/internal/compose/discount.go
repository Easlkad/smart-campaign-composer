package compose

import (
	"fmt"
	"regexp"
	"slices"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/validation"
)

// percentage matches the forms %30, 30% and "yüzde 30".
var percentage = regexp.MustCompile(`(?i)(\d+)\s?%|(?:%|yüzde)\s?(\d+)`)

// findInventedDiscounts warns about percentages that the brief does not
// mention. It does not block them: "yüzde otuz" in the brief, for example,
// is not recognized.
func findInventedDiscounts(brief string, written content.Content) []validation.Problem {
	promised := findPercentages(brief)
	warnings := []validation.Problem{}
	for _, field := range written.Fields() {
		for _, value := range findPercentages(field.Text) {
			if !slices.Contains(promised, value) {
				warnings = append(warnings, validation.Problem{
					Path: field.Name, Message: fmt.Sprintf("mentions %s%%, which is not in the brief", value),
				})
			}
		}
	}
	return warnings
}

// findPercentages returns every value once, in the order of the text.
func findPercentages(text string) []string {
	var found []string
	for _, match := range percentage.FindAllStringSubmatch(text, -1) {
		if value := match[1] + match[2]; !slices.Contains(found, value) {
			found = append(found, value)
		}
	}
	return found
}
