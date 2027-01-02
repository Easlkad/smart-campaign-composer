package compose

import (
	"strconv"

	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/validation"
)

const codeSimilarToA = "similar_to_a" // The value is the percentage of the shared words.

// findSimilarSubject warns when an A/B test would compare almost the same
// subject with itself. Only the marketer decides whether that matters, so it
// never asks the model again. With the current prompt, no SMS and no body has
// been this similar.
func findSimilarSubject(alternative *Alternative, written content.Content) []validation.Problem {
	warnings := validation.Problems{}
	if alternative == nil {
		return warnings
	}
	if shared := content.SharedWords(alternative.Original.EmailSubject, written.EmailSubject); shared > content.MaxSharedWords {
		percent := strconv.FormatFloat(shared*100, 'f', 0, 64)
		warnings.AddCoded("email_subject", codeSimilarToA, percent, "shares %s%% of its words with text a", percent)
	}
	return warnings
}
