package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"smart-campaign-composer/internal/seed"
)

// Dollars for a million tokens of Claude Haiku 5.5.
const inputPrice, outputPrice = 0.10, 0.50

var verdicts = []string{correct, warned, needlessWarning, silent, wrongLanguage, noAnswer}

func report(s shape, cases []testCase, records []record) {
	byID := map[string]testCase{}
	for _, c := range cases {
		byID[c.id()] = c
	}
	groups, perCase := newTable(), newTable()
	var input, output int64
	var durations []int64
	corrected := 0
	for _, r := range records {
		c, known := byID[r.Case]
		if !known {
			continue
		}
		verdict, problem := judgeRecord(s, c, r)
		groups.add(areaOf(c), verdict)
		groups.add("  "+c.Group, verdict)
		perCase.add(c.id(), verdict)
		if verdict != correct {
			fmt.Printf("%-22s %s %s %s\n", verdict, r.Case, strings.Join(r.Answers, " => "), problem)
		}
		input, output = input+r.InputTokens, output+r.OutputTokens
		durations = append(durations, r.Milliseconds)
		if len(r.Answers) > 1 {
			corrected++
		}
	}

	fmt.Printf("\nSHAPE %s\n", s.name)
	groups.print(true)
	fmt.Println("not always right:")
	perCase.print(false)
	slices.Sort(durations)
	fmt.Printf("%d briefs, %d corrected, %d input and %d output tokens, $%.3f, median %d ms, p95 %d ms\n",
		len(durations), corrected, input, output, (float64(input)*inputPrice+float64(output)*outputPrice)/1e6,
		durations[len(durations)/2], durations[len(durations)*95/100])
}

// areaOf separates what is new from what must not get worse.
func areaOf(c testCase) string {
	if c.Group == "compound" || c.Group == "looks-compound" {
		return c.Group
	}
	return "existing"
}

func judgeRecord(s shape, c testCase, r record) (string, string) {
	if r.Error != "" || len(r.Answers) == 0 {
		return c.judge(proposal{}, errors.New("no answer")), r.Error
	}
	p, err := s.verify([]byte(r.Answers[len(r.Answers)-1]), seed.Vocabulary())
	if err != nil {
		return c.judge(p, err), err.Error()
	}
	return c.judge(p, nil), ""
}

type table struct {
	order  []string
	counts map[string]map[string]int
}

func newTable() *table { return &table{counts: map[string]map[string]int{}} }

func (t *table) add(row, verdict string) {
	if t.counts[row] == nil {
		t.counts[row] = map[string]int{}
		t.order = append(t.order, row)
	}
	t.counts[row][verdict]++
}

func (t *table) print(withPerfect bool) {
	for _, row := range t.order {
		total := 0
		var others []string
		for _, verdict := range verdicts {
			count := t.counts[row][verdict]
			total += count
			if verdict != correct && count > 0 {
				others = append(others, fmt.Sprintf("%s %d", verdict, count))
			}
		}
		if withPerfect || t.counts[row][correct] < total {
			fmt.Printf("%-36s %d/%d  %s\n", row, t.counts[row][correct], total, strings.Join(others, ", "))
		}
	}
}
