package compose

import (
	"slices"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/validation"
)

const codeInventedLink = "invented_link" // The value is the link.

// findInventedLinks warns about links that the brief does not contain. The
// site may be trusted, but nobody has said that the page exists. Other links
// are problems already.
func findInventedLinks(brief string, written content.Content, trusted content.Sites) []validation.Problem {
	given := content.FindLinks(brief)
	warnings := validation.Problems{}
	for _, field := range written.Fields() {
		for _, link := range content.FindLinks(field.Text) {
			if trusted.Trust(link) && !slices.ContainsFunc(given, link.SameTarget) {
				warnings.AddCoded(field.Name, codeInventedLink, link.Text, "contains %s, which is not in the brief", link.Text)
			}
		}
	}
	return warnings
}
