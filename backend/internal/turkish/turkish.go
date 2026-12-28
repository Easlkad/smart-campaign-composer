// Package turkish compares text by Turkish letter rules, where "i" pairs
// with "İ" and "ı" pairs with "I".
package turkish

import (
	"strings"
	"unicode"
)

// EqualFold reports whether two texts differ only in letter case.
func EqualFold(a, b string) bool {
	return toUpper(a) == toUpper(b)
}

func toUpper(text string) string {
	return strings.ToUpperSpecial(unicode.TurkishCase, text)
}
