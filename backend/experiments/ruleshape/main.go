// Command ruleshape compares ways to write a segment rule: a flat list, common
// conditions with alternative groups, and a tree. It asks Claude the same
// briefs in each shape. The application had the flat list then and has the
// groups now. See docs/claude-api/rule-shapes.md.
//
// The raw answers go to -answers. With -rejudge they are judged again without
// asking, so a mistake in an expected answer costs nothing.
package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/seed"
)

//go:embed groups_prompt.md
var groupsPrompt string

//go:embed groups2_prompt.md
var groups2Prompt string

//go:embed guarded_prompt.md
var guardedPrompt string

//go:embed tree_prompt.md
var treePrompt string

// record is one line of the answers file.
type record struct {
	Shape        string   `json:"shape"`
	Case         string   `json:"case"`
	Answers      []string `json:"answers"` // Two when the first was rejected.
	Error        string   `json:"error,omitempty"`
	InputTokens  int64    `json:"input_tokens"`
	OutputTokens int64    `json:"output_tokens"`
	Milliseconds int64    `json:"ms"`
}

func main() {
	shapeName := flag.String("shape", "", "flat, groups, groups-2, groups-guarded or tree")
	casePaths := flag.String("cases", "", "files with briefs, separated by commas")
	answersPath := flag.String("answers", "", "file for the raw answers")
	rejudge := flag.Bool("rejudge", false, "judge the saved answers again without asking")
	repeats := flag.Int("repeats", 3, "how often each brief is asked")
	parallel := flag.Int("parallel", 8, "how many briefs are asked at the same time")
	only := flag.String("only", "", "regular expression that selects cases by group/name")
	flag.Parse()

	err := run(*shapeName, strings.Split(*casePaths, ","), *answersPath, *rejudge, *repeats, *parallel, regexp.MustCompile(*only))
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed:", err)
		os.Exit(1)
	}
}

func run(shapeName string, casePaths []string, answersPath string, rejudge bool, repeats, parallel int, only *regexp.Regexp) error {
	index := slices.IndexFunc(shapes, func(s shape) bool { return s.name == shapeName })
	if index < 0 {
		return errors.New("unknown shape")
	}
	cases, err := loadCases(casePaths)
	if err != nil {
		return err
	}
	cases = slices.DeleteFunc(cases, func(c testCase) bool { return !only.MatchString(c.id()) })

	var records []record
	if rejudge {
		records, err = readRecords(answersPath)
		records = slices.DeleteFunc(records, func(r record) bool { return r.Shape != shapeName })
	} else {
		if shapes[index].schema == nil {
			return errors.New("the application no longer writes flat rules, so this shape can only be judged again")
		}
		records = askAll(shapes[index], cases, repeats, parallel)
		err = writeRecords(answersPath, records)
	}
	if err != nil {
		return err
	}
	report(shapes[index], cases, records)
	return nil
}

func askAll(s shape, cases []testCase, repeats, parallel int) []record {
	records := make([]record, len(cases)*repeats)
	places := make(chan struct{}, parallel)
	var asking sync.WaitGroup
	for i := range records {
		places <- struct{}{}
		asking.Go(func() {
			records[i] = askOnce(s, cases[i/repeats])
			<-places
		})
	}
	asking.Wait()
	return records
}

// askOnce gives the model one chance to correct itself, like the application.
func askOnce(s shape, c testCase) record {
	r := record{Shape: s.name, Case: c.id()}
	started := time.Now()

	m := newModel(s, &r)
	request := compose.SegmentRequest{Brief: c.Brief, Vocabulary: seed.Vocabulary()}
	for range 2 {
		answer, err := m.ProposeSegment(context.Background(), request)
		if err != nil {
			r.Error = err.Error()
			break
		}
		r.Answers = append(r.Answers, string(answer))
		_, problem := s.verify(answer, request.Vocabulary)
		if problem == nil {
			break
		}
		request.Correction = &compose.Correction{RejectedAnswer: string(answer), Problem: problem.Error()}
	}
	r.Milliseconds = time.Since(started).Milliseconds()
	return r
}

// AddTokens lets the record count for the model of the application.
func (r *record) AddTokens(input, output int64) {
	r.InputTokens += input
	r.OutputTokens += output
}

func newModel(s shape, usage *record) compose.SegmentModel {
	cfg := config.LoadLLM(os.Getenv)
	return &shapedModel{
		client: anthropic.NewClient(option.WithAPIKey(cfg.AnthropicAPIKey)),
		name:   cfg.AnthropicModel, prompt: s.prompt, shape: s, usage: usage,
	}
}

// shapedModel asks like claude.Model does, but with another prompt and schema.
type shapedModel struct {
	client       anthropic.Client
	name, prompt string
	shape        shape
	usage        *record
}

func (m *shapedModel) ProposeSegment(ctx context.Context, request compose.SegmentRequest) ([]byte, error) {
	input := map[string]string{"brief": request.Brief}
	if request.Correction != nil {
		input["rejected_answer"] = request.Correction.RejectedAnswer
		input["problem"] = request.Correction.Problem
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	message, err := m.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     m.name,
		MaxTokens: 8000,
		System:    []anthropic.TextBlockParam{{Text: m.prompt}},
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(string(encoded)))},
		OutputConfig: anthropic.OutputConfigParam{
			Effort: anthropic.OutputConfigEffortMedium,
			Format: anthropic.JSONOutputFormatParam{Schema: m.shape.schema(request.Vocabulary)},
		},
	})
	if err != nil {
		return nil, err
	}
	m.usage.AddTokens(message.Usage.InputTokens, message.Usage.OutputTokens)
	if message.StopReason != anthropic.StopReasonEndTurn {
		return nil, fmt.Errorf("stopped with %q", message.StopReason)
	}
	var answer strings.Builder
	for _, block := range message.Content {
		if text, ok := block.AsAny().(anthropic.TextBlock); ok {
			answer.WriteString(text.Text)
		}
	}
	return []byte(answer.String()), nil
}

func writeRecords(path string, records []record) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	encoder.SetEscapeHTML(false)
	for _, r := range records {
		if err := encoder.Encode(r); err != nil {
			return err
		}
	}
	return nil
}

func readRecords(path string) ([]record, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var records []record
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var r record
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, lines.Err()
}
