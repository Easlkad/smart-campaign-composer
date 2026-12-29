// Command eval asks the language model a fixed set of briefs and reports how
// many answers are right. The answers go to stdout, the log goes to stderr.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"regexp"
	"sync/atomic"
	"time"

	"smart-campaign-composer/internal/config"
	"smart-campaign-composer/internal/eval"
	"smart-campaign-composer/internal/llm/claude"
	"smart-campaign-composer/internal/llm/mock"
	"smart-campaign-composer/internal/seed"
)

func main() {
	repeats := flag.Int("repeats", 3, "how often each brief is asked")
	parallel := flag.Int("parallel", 8, "how many briefs are asked at the same time")
	only := flag.String("only", "", "regular expression that selects cases by group/name")
	flag.Parse()
	selected, err := regexp.Compile(*only)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid -only:", err)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, eval.Options{Repeats: *repeats, Parallel: *parallel, Only: selected}); err != nil {
		fmt.Fprintln(os.Stderr, "eval failed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, options eval.Options) error {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	usage := &tokens{}
	model, name := newModel(config.LoadLLM(os.Getenv), usage, logger)
	customers := eval.Customers{Known: seed.Vocabulary(), Longest: seed.LongestValues()}

	startedAt := time.Now()
	fmt.Printf("model %s, %d repeats, %s\n\n", name, options.Repeats, startedAt.UTC().Format(time.RFC3339))
	if err := eval.Run(ctx, model, customers, options, os.Stdout); err != nil {
		return err
	}
	fmt.Printf("\n%d answers, %d input and %d output tokens, %s\n",
		usage.answers.Load(), usage.input.Load(), usage.output.Load(), time.Since(startedAt).Round(time.Second))
	return nil
}

func newModel(cfg config.LLM, usage *tokens, logger *slog.Logger) (eval.Model, string) {
	if cfg.AnthropicAPIKey == "" {
		return mock.Model{}, "mock (set ANTHROPIC_API_KEY to ask Claude)"
	}
	return claude.New(cfg.AnthropicAPIKey, cfg.AnthropicModel, usage, logger), cfg.AnthropicModel
}

// tokens adds up what the eval costs.
type tokens struct{ answers, input, output atomic.Int64 }

func (t *tokens) AddTokens(input, output int64) {
	t.answers.Add(1)
	t.input.Add(input)
	t.output.Add(output)
}
