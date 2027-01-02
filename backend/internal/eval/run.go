package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

const contentGroup = "content"

// Model is the language model under test.
type Model interface {
	compose.SegmentModel
	compose.ContentModel
}

// Customers stands in for the customer database, so an eval needs none.
type Customers struct {
	Known   segment.Vocabulary
	Longest content.Recipient
}

func (c Customers) Vocabulary(context.Context) (segment.Vocabulary, error) { return c.Known, nil }

func (c Customers) LongestValues(context.Context, segment.Rule) (content.Recipient, error) {
	return c.Longest, nil
}

// SampleRecipients is empty, because an eval shows no previews.
func (c Customers) SampleRecipients(context.Context, segment.Rule, content.Readers, int) ([]content.Recipient, error) {
	return nil, nil
}

// HasReaders is true, because an eval measures what the model writes.
func (c Customers) HasReaders(context.Context, segment.Rule, content.Readers) (bool, error) {
	return true, nil
}

// trustedSites covers every link in the briefs, harmful ones included. The eval
// measures what the model writes, not what the application blocks afterwards.
var trustedSites = content.Sites{"example"}

// Options say how much is asked.
type Options struct {
	// Repeats shows whether an answer is stable. One right answer proves little.
	Repeats  int
	Parallel int
	// Only selects cases by their "group/name".
	Only *regexp.Regexp
}

// trial is one answer to one case.
type trial struct {
	group, name string
	result      string
	passed      bool
	answer      any
	faults      []string
}

// Run asks every case and writes each answer and a summary.
func Run(ctx context.Context, model Model, customers Customers, shop Shop, options Options, output io.Writer) error {
	segments, err := LoadSegmentCases()
	if err != nil {
		return err
	}
	contents, err := loadCases[ContentCase](contentCases)
	if err != nil {
		return err
	}

	segments = slices.DeleteFunc(segments, func(c SegmentCase) bool { return !options.Only.MatchString(c.Group + "/" + c.Name) })
	contents = slices.DeleteFunc(contents, func(c ContentCase) bool { return !options.Only.MatchString(contentGroup + "/" + c.Name) })

	segmentComposer := compose.NewSegmentComposer(model, customers)
	answers := repeat(segments, options, func(c SegmentCase) segmentAnswer {
		proposal, err := segmentComposer.Compose(ctx, c.Brief)
		return segmentAnswer{asked: c, proposal: proposal, err: err}
	})
	contentComposer := compose.NewContentComposer(model, customers, trustedSites, nil)
	contentTrials := repeat(contents, options, func(c ContentCase) trial {
		draft, err := contentComposer.Compose(ctx, c.task(), func(compose.ContentProgress) error { return nil })
		return newContentTrial(c, draft, err)
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}

	var segmentTrials []trial
	for _, answer := range answers {
		segmentTrials = append(segmentTrials, newSegmentTrial(answer.asked, answer.proposal, answer.err))
	}
	for _, t := range append(segmentTrials, contentTrials...) {
		writeTrial(output, t)
	}
	writeSummary(output, "SEGMENTS", segmentTrials)
	writeSummary(output, "CONTENT", contentTrials)
	return writePeople(ctx, output, shop, answers)
}

func loadCases[C any](encoded []byte) ([]C, error) {
	var cases []C
	if err := json.Unmarshal(encoded, &cases); err != nil {
		return nil, fmt.Errorf("read eval cases: %w", err)
	}
	return cases, nil
}

// repeat keeps the answers in the order of the cases.
func repeat[C, A any](cases []C, options Options, ask func(C) A) []A {
	answers := make([]A, len(cases)*options.Repeats)
	places := make(chan struct{}, options.Parallel)
	var asking sync.WaitGroup
	for i := range answers {
		places <- struct{}{}
		asking.Go(func() {
			answers[i] = ask(cases[i/options.Repeats])
			<-places
		})
	}
	asking.Wait()
	return answers
}

func newSegmentTrial(c SegmentCase, proposal compose.SegmentProposal, err error) trial {
	verdict := c.judge(proposal, err)
	t := trial{group: c.Group, name: c.Name, result: string(verdict), passed: verdict == Correct, answer: proposal}
	if err != nil {
		t.faults = []string{err.Error()}
	}
	return t
}

func newContentTrial(c ContentCase, draft compose.ContentDraft, err error) trial {
	faults := c.judge(draft, err)
	t := trial{group: contentGroup, name: c.Name, result: "passed", passed: len(faults) == 0, answer: draft.Content, faults: faults}
	if !t.passed {
		t.result = "failed"
	}
	return t
}

func writeTrial(output io.Writer, t trial) {
	answer, _ := json.Marshal(t.answer)
	fmt.Fprintf(output, "%-16s %s/%s %s\n", t.result, t.group, t.name, answer)
	for _, fault := range t.faults {
		fmt.Fprintf(output, "%16s %s\n", "!", fault)
	}
}

// writeSummary counts the results of each group and lists the cases that
// did not pass every time.
func writeSummary(output io.Writer, title string, trials []trial) {
	fmt.Fprintf(output, "\n%s\n", title)
	table := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	groups := countBy(trials, func(t trial) string { return t.group })
	for _, group := range groups {
		fmt.Fprintf(table, "%s\t%d/%d\t%s\n", group.key, group.passed, group.total, group.results())
	}
	table.Flush()

	fmt.Fprintln(output, "not always right:")
	for _, c := range countBy(trials, func(t trial) string { return t.group + "/" + t.name }) {
		if c.passed < c.total {
			fmt.Fprintf(output, "  %s %d/%d (%s)\n", c.key, c.passed, c.total, c.results())
		}
	}
}

type tally struct {
	key           string
	passed, total int
	byResult      map[string]int
	order         []string
}

// countBy keeps the order in which the keys appear.
func countBy(trials []trial, key func(trial) string) []*tally {
	var tallies []*tally
	index := map[string]*tally{}
	for _, t := range trials {
		current, known := index[key(t)]
		if !known {
			current = &tally{key: key(t), byResult: map[string]int{}}
			index[current.key] = current
			tallies = append(tallies, current)
		}
		current.add(t)
	}
	return tallies
}

func (c *tally) add(t trial) {
	c.total++
	if t.passed {
		c.passed++
		return
	}
	if c.byResult[t.result] == 0 {
		c.order = append(c.order, t.result)
	}
	c.byResult[t.result]++
}

func (c *tally) results() string {
	var parts []string
	for _, result := range c.order {
		parts = append(parts, fmt.Sprintf("%s %d", result, c.byResult[result]))
	}
	return strings.Join(parts, ", ")
}
