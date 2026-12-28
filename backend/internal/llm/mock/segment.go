// Package mock imitates the LLM with simple keyword rules, so that the
// application and its tests run without an API key.
package mock

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/segment"
	"smart-campaign-composer/internal/turkish"
)

const defaultWithinDays = 30

var (
	everyoneWords = regexp.MustCompile(`(?i)(herkes|tüm müşteri|bütün müşteri)`)
	cartWords     = regexp.MustCompile(`(?i)sepet`)
	noOrderWords  = regexp.MustCompile(`(?i)(satın almayan|alışveriş yapmayan|sipariş vermeyen)`)
	period        = regexp.MustCompile(`(?i)son (\d{1,3}) gün`)
)

// Model understands only a few Turkish phrases. Its answers go through the
// same verification as the answers of the real model.
type Model struct{}

func (Model) ProposeSegment(_ context.Context, request compose.SegmentRequest) ([]byte, error) {
	words := splitWords(request.Brief)
	withinDays := findPeriod(request.Brief)
	category := ""
	if categories := findKnown(words, request.Vocabulary.Categories); len(categories) > 0 {
		category = categories[0]
	}

	conditions := []segment.Condition{}
	if cities := findKnown(words, request.Vocabulary.Cities); len(cities) > 0 {
		conditions = append(conditions, segment.City{Cities: cities})
	}
	if cartWords.MatchString(request.Brief) {
		conditions = append(conditions, segment.Carts{
			Count: segment.AtLeast(1), WithinDays: withinDays, Category: category,
		})
	}
	if noOrderWords.MatchString(request.Brief) {
		conditions = append(conditions, segment.Orders{Count: segment.AtMost(0), WithinDays: withinDays})
	}

	unsupported := []string{}
	if len(conditions) == 0 && !everyoneWords.MatchString(request.Brief) {
		// No conditions means "everyone", which must never be a guess.
		unsupported = append(unsupported, request.Brief)
	}
	return json.Marshal(compose.SegmentProposal{
		Rule:        segment.Rule{Conditions: conditions},
		Unsupported: unsupported,
	})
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
