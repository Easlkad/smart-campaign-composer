package mock

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/turkish"
)

const defaultWithinDays = 30

var (
	everyoneWords = regexp.MustCompile(`(?i)(herkes|tüm müşteri|bütün müşteri|everyone|all customers)`)
	cartWords     = regexp.MustCompile(`(?i)(sepet|\bcarts?\b)`)
	noOrderWords  = regexp.MustCompile(`(?i)(satın almayan|alışveriş yapmayan|sipariş vermeyen|did not buy|without buying)`)
	// genderWords ask for something that no customer record contains.
	genderWords = regexp.MustCompile(`(?i)(kadın|erkek)`)
	period      = regexp.MustCompile(`(?i)(?:son|last) (\d{1,3}) (?:gün|days)`)
	discount    = regexp.MustCompile(`%\s?(\d{1,2})|(\d{1,2})\s?%`)
	// orWords join two sides, each with conditions of its own.
	orWords = regexp.MustCompile(`(?i)\s(?:veya|ya\s*da|or)\s`)
	// languageWish says which language the messages should be in.
	languageWish = regexp.MustCompile(`(?i)(mesaj|metin|sms)\p{L}* [^.]*([iİ]ngilizce|türkçe|almanca)[^.]*|\b(messages?|texts?|write)\b[^.]* in (english|turkish|german)\b`)
	// englishWords are not found in a Turkish brief.
	englishWords = regexp.MustCompile(`(?i)\b(the|and|to|for|our|all|who|with|customers)\b`)
)

func (Model) ProposeSegment(_ context.Context, request compose.SegmentRequest) ([]byte, error) {
	rule := findRule(request.Brief, request.Vocabulary)
	unsupported := []segment.Gap{}
	if rule.SelectsEveryone() && !everyoneWords.MatchString(request.Brief) {
		// No conditions means "everyone", which must never be a guess.
		unsupported = append(unsupported, segment.Gap{Quote: request.Brief, Reason: segment.NotSelectable})
	}
	if gender := genderWords.FindString(request.Brief); gender != "" && len(unsupported) == 0 {
		unsupported = append(unsupported, segment.Gap{Quote: gender, Reason: segment.NotSelectable})
	}
	if wish := languageWish.FindString(request.Brief); wish != "" {
		unsupported = append(unsupported, segment.Gap{Quote: wish, Reason: segment.MessageLanguage})
	}
	return json.Marshal(compose.SegmentProposal{
		Language:    findLanguage(request.Brief),
		Rule:        rule,
		Unsupported: unsupported,
	})
}

// findRule reads an "or" only when both of its sides have conditions. An "or"
// before a city or a category continues a list: "Ankara or İzmir".
func findRule(brief string, vocabulary segment.Vocabulary) segment.Rule {
	sides := orWords.Split(brief, 2)
	if len(sides) == 2 && !startsWithKnown(sides[1], vocabulary) {
		first, second := findConditions(sides[0], vocabulary), findConditions(sides[1], vocabulary)
		if len(first) > 0 && len(second) > 0 {
			return segment.Rule{Conditions: []segment.Condition{}, AnyOf: []segment.Group{{Conditions: first}, {Conditions: second}}}
		}
	}
	return segment.Rule{Conditions: findConditions(brief, vocabulary)}
}

func startsWithKnown(text string, vocabulary segment.Vocabulary) bool {
	words := splitWords(text)
	return len(words) > 0 && len(findKnown(words[:1], slices.Concat(vocabulary.Cities, vocabulary.Categories))) > 0
}

func findConditions(text string, vocabulary segment.Vocabulary) []segment.Condition {
	words := splitWords(text)
	withinDays := findPeriod(text)
	category := ""
	if categories := findKnown(words, vocabulary.Categories); len(categories) > 0 {
		category = categories[0]
	}

	conditions := []segment.Condition{}
	if cities := findKnown(words, vocabulary.Cities); len(cities) > 0 {
		conditions = append(conditions, segment.City{Cities: cities})
	}
	if cartWords.MatchString(text) {
		conditions = append(conditions, segment.Carts{
			Count: segment.AtLeast(1), WithinDays: withinDays, Category: category,
		})
	}
	if noOrderWords.MatchString(text) {
		conditions = append(conditions, segment.Orders{Count: segment.AtMost(0), WithinDays: withinDays})
	}
	return conditions
}

func findLanguage(brief string) string {
	if englishWords.MatchString(brief) {
		return "en"
	}
	return "tr"
}

// findDiscount returns the digits of the first percentage, or nothing.
func findDiscount(brief string) string {
	match := discount.FindStringSubmatch(brief)
	if match == nil {
		return ""
	}
	return match[1] + match[2]
}

func splitWords(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) })
}

func findKnown(words, known []string) []string {
	var found []string
	for _, candidate := range known {
		for _, word := range words {
			if turkish.EqualFold(word, candidate) {
				found = append(found, candidate)
				break
			}
		}
	}
	return found
}

func findPeriod(brief string) int {
	match := period.FindStringSubmatch(brief)
	if match == nil {
		return defaultWithinDays
	}
	days, err := strconv.Atoi(match[1])
	if err != nil {
		return defaultWithinDays
	}
	return days
}
