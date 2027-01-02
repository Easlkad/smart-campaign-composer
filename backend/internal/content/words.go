package content

import (
	"strings"
	"unicode"
)

// MaxSharedWords still lets both texts of an A/B test state the same facts.
const MaxSharedWords = 0.5

// Words returns the words in lower case, without numbers.
func Words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
}

// oneKindOfI makes "KIŞLIK" and "kışlık" the same word in every language.
var oneKindOfI = strings.NewReplacer("İ", "i", "I", "i", "ı", "i")

// SharedWords divides the words that both texts have by all their words.
func SharedWords(a, b string) float64 {
	inA, all, common := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, word := range Words(oneKindOfI.Replace(a)) {
		inA[word], all[word] = true, true
	}
	for _, word := range Words(oneKindOfI.Replace(b)) {
		all[word] = true
		if inA[word] {
			common[word] = true
		}
	}
	return float64(len(common)) / float64(max(len(all), 1))
}
