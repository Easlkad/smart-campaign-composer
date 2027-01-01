package compose

import (
	"math/big"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PersonalDataKind says what was found. The value itself is never passed on,
// so that it cannot end up in an answer or a log.
type PersonalDataKind string

const (
	PhoneNumber  PersonalDataKind = "phone_number"
	EmailAddress PersonalDataKind = "email_address"
	NationalID   PersonalDataKind = "national_id"
	BankAccount  PersonalDataKind = "bank_account"
	CardNumber   PersonalDataKind = "card_number"
)

// PersonalDataError stops a request before the model sees it.
type PersonalDataError struct {
	Kinds []PersonalDataKind
	// InOriginal means text A of an A/B test instead of the brief.
	InOriginal bool
}

func (e *PersonalDataError) Error() string {
	return "the text for the model contains personal data"
}

var (
	// Only mobile numbers belong to a person. The landline, 0850 and 444
	// numbers of a shop are a normal part of a campaign.
	turkishMobile = regexp.MustCompile(`(?:(?:\+|00)?90|0)?[\s.()-]*5\d{2}[\s.()-]*\d{3}[\s.()-]*\d{2}[\s.()-]*\d{2}`)
	foreignPhone  = regexp.MustCompile(`(?:\+|00)[1-9](?:[\s.()-]*\d){8,13}`)
	elevenDigits  = regexp.MustCompile(`[1-9]\d{10}`)
	cardNumber    = regexp.MustCompile(`[2-6]\d{3}(?:[ -]?\d{4}){3}|3[47]\d{2}[ -]?\d{6}[ -]?\d{5}`)
	iban          = regexp.MustCompile(`(?i)TR(?: ?\d){24}|DE(?: ?\d){20}|GB ?\d ?\d(?: ?[A-Z]){4}(?: ?\d){14}`)
	emailAddress  = regexp.MustCompile(`(?i)([\p{L}\d._%+-]+)@[\p{L}\d-]+(?:\.[\p{L}\d-]+)+`)
)

// sharedMailboxes are read by a department, not by one person.
var sharedMailboxes = []string{
	"info", "bilgi", "destek", "support", "iletisim", "contact", "hello", "merhaba", "musteri", "musterihizmetleri", "satis", "sales", "help", "kvkk",
}

// findPersonalData recognizes what has a fixed form. It cannot recognize a
// name or a street, which is why the whole text is stopped instead of masking
// only the numbers in it.
func findPersonalData(text string) []PersonalDataKind {
	text = withPlainDigits(text)
	isPersonalMailbox := func(address string) bool {
		name, _, _ := strings.Cut(strings.ToLower(address), "@")
		return !slices.Contains(sharedMailboxes, name)
	}
	isForeign := func(number string) bool { return !strings.HasPrefix(strings.TrimLeft(onlyDigits(number), "0"), "90") }

	var found []PersonalDataKind
	for _, search := range []struct {
		kind    PersonalDataKind
		pattern *regexp.Regexp
		isValid func(string) bool
	}{
		{PhoneNumber, turkishMobile, nil},
		{PhoneNumber, foreignPhone, isForeign},
		{EmailAddress, emailAddress, isPersonalMailbox},
		{NationalID, elevenDigits, isNationalID},
		{BankAccount, iban, isIBAN},
		{CardNumber, cardNumber, isCardNumber},
	} {
		if !slices.Contains(found, search.kind) && contains(text, search.pattern, search.isValid) {
			found = append(found, search.kind)
		}
	}
	return found
}

// contains ignores matches that are only a part of a longer word or number.
func contains(text string, pattern *regexp.Regexp, isValid func(string) bool) bool {
	for _, place := range pattern.FindAllStringIndex(text, -1) {
		before, _ := utf8.DecodeLastRuneInString(text[:place[0]])
		after, _ := utf8.DecodeRuneInString(text[place[1]:])
		match := text[place[0]:place[1]]
		if !isWordCharacter(before) && !isWordCharacter(after) && (isValid == nil || isValid(match)) {
			return true
		}
	}
	return false
}

func isWordCharacter(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// withPlainDigits also covers numbers in Arabic and Persian writing.
func withPlainDigits(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '٠' && r <= '٩':
			return '0' + r - '٠'
		case r >= '۰' && r <= '۹':
			return '0' + r - '۰'
		}
		return r
	}, text)
}

func onlyDigits(text string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, text)
}

// isNationalID checks the last two digits of a Turkish identity number, which
// are computed from the others.
func isNationalID(number string) bool {
	odd, even := 0, 0
	for i := range 9 {
		if i%2 == 0 {
			odd += int(number[i] - '0')
		} else {
			even += int(number[i] - '0')
		}
	}
	tenth := ((odd*7-even)%10 + 10) % 10
	eleventh := (odd + even + tenth) % 10
	return int(number[9]-'0') == tenth && int(number[10]-'0') == eleventh
}

// isCardNumber applies the Luhn checksum.
func isCardNumber(text string) bool {
	digits := onlyDigits(text)
	sum := 0
	for i := range len(digits) {
		digit := int(digits[len(digits)-1-i] - '0')
		if i%2 == 1 {
			digit *= 2
		}
		sum += digit/10 + digit%10
	}
	return sum%10 == 0
}

// isIBAN moves the country and its checksum to the end, writes letters as
// numbers from 10 and expects the remainder 1, as ISO 13616 says.
func isIBAN(text string) bool {
	account := strings.ToUpper(strings.ReplaceAll(text, " ", ""))
	var number strings.Builder
	for _, r := range account[4:] + account[:4] {
		if unicode.IsLetter(r) {
			number.WriteString(big.NewInt(int64(r - 'A' + 10)).String())
		} else {
			number.WriteRune(r)
		}
	}
	value, ok := new(big.Int).SetString(number.String(), 10)
	return ok && new(big.Int).Mod(value, big.NewInt(97)).Int64() == 1
}
