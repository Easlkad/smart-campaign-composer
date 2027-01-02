// Package turkish compares text by Turkish letter rules, where "i" pairs
// with "İ" and "ı" pairs with "I".
package turkish

import (
	"strings"
	"unicode"
)

// EqualFold reports whether two texts differ only in letter case.
func EqualFold(a, b string) bool {
	return ToUpper(a) == ToUpper(b)
}

// ContainsFold reports whether text contains part in any letter case.
func ContainsFold(text, part string) bool {
	return strings.Contains(ToUpper(text), ToUpper(part))
}

// ToUpper keeps the number of characters.
func ToUpper(text string) string {
	return strings.ToUpperSpecial(unicode.TurkishCase, text)
}
