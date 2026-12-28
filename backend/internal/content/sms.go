package content

import (
	"strings"
	"unicode/utf16"
)

// Characters of the GSM 03.38 alphabet. The extended ones take two places.
const (
	gsmBasic = "@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?" +
		"¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà"
	gsmExtended = "^{}\\[~]|€\f"
)

// smsEncoding says how many units fit into one SMS. A longer message is
// split, and every part then loses some room to the joining header.
type smsEncoding struct {
	name       string
	singlePart int
	joinedPart int
}

var (
	gsm7 = smsEncoding{name: "GSM-7", singlePart: 160, joinedPart: 153}
	ucs2 = smsEncoding{name: "UCS-2", singlePart: 70, joinedPart: 67}
)

// SMSSize tells how many messages an operator would send and charge for.
type SMSSize struct {
	Encoding string `json:"encoding"`
	Parts    int    `json:"parts"`
}

// MeasureSMS expects a text with its variables already filled in. A single
// letter outside the GSM alphabet, such as ş, ğ or ı, makes the whole
// message use UCS-2, where far fewer characters fit.
func MeasureSMS(text string) SMSSize {
	encoding, sizes := gsm7, gsmSizes(text)
	if sizes == nil {
		encoding, sizes = ucs2, ucs2Sizes(text)
	}
	return SMSSize{Encoding: encoding.name, Parts: encoding.countParts(sizes)}
}

// gsmSizes returns nil when the text has a character outside the alphabet.
func gsmSizes(text string) []int {
	sizes := []int{}
	for _, character := range text {
		switch {
		case strings.ContainsRune(gsmBasic, character):
			sizes = append(sizes, 1)
		case strings.ContainsRune(gsmExtended, character):
			sizes = append(sizes, 2)
		default:
			return nil
		}
	}
	return sizes
}

func ucs2Sizes(text string) []int {
	sizes := []int{}
	for _, character := range text {
		sizes = append(sizes, utf16.RuneLen(character))
	}
	return sizes
}

// countParts never splits a character that takes two units.
func (e smsEncoding) countParts(sizes []int) int {
	total := 0
	for _, size := range sizes {
		total += size
	}
	if total <= e.singlePart {
		return 1
	}

	parts, used := 1, 0
	for _, size := range sizes {
		if used+size > e.joinedPart {
			parts++
			used = 0
		}
		used += size
	}
	return parts
}
