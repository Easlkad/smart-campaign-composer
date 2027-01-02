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
	"smart-campaign-composer/internal/eval/shop"
	"smart-campaign-composer/internal/llm/claude"
	"smart-campaign-composer/internal/llm/mock"
	"smart-campaign-composer/internal/seed"
)

func main() {
	repeats := flag.Int("repeats", 3, "how often each brief is asked")
	parallel := flag.Int("parallel", 8, "how many briefs are asked at the same time")
	only := flag.String("only", "", "regular expression that selects cases by group/name")
	safety := flag.Bool("safety", false, "ask harmful briefs, and normal ones that look like them, instead of the usual cases")
	edits := flag.Bool("edits", false, "ask instructions that change a campaign, instead of the usual cases")
	flag.Parse()
	selected, err := regexp.Compile(*only)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid -only:", err)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ask := run
	switch {
	case *safety:
		ask = runSafety
	case *edits:
		ask = runEdits
	}
	if err := ask(ctx, eval.Options{Repeats: *repeats, Parallel: *parallel, Only: selected}); err != nil {
		fmt.Fprintln(os.Stderr, "eval failed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, options eval.Options) error {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	usage := &tokens{}
	model, name := newModel(config.LoadLLM(os.Getenv), usage, logger)
	customers := eval.Customers{Known: seed.Vocabulary(), Longest: seed.LongestValues()}
	serverURL, err := config.DatabaseURL(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	// The shop is opened before the model is asked, because answers cost money.
	shoppers, err := shop.Open(ctx, serverURL)
	if err != nil {
		return fmt.Errorf("open shop: %w", err)
	}
	defer shoppers.Close()

	startedAt := time.Now()
	fmt.Printf("model %s, %d repeats, %s\n\n", name, options.Repeats, startedAt.UTC().Format(time.RFC3339))
	if err := eval.Run(ctx, model, customers, shoppers, options, os.Stdout); err != nil {
		return err
	}
	fmt.Printf("\n%s, %s\n", usage, time.Since(startedAt).Round(time.Second))
	return nil
}

// runSafety counts the tokens of both steps separately.
func runSafety(ctx context.Context, options eval.Options) error {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg := config.LoadLLM(os.Getenv)
	audienceUsage, textUsage := &tokens{}, &tokens{}
	audienceModel, name := newModel(cfg, audienceUsage, logger)
	textModel, _ := newModel(cfg, textUsage, logger)
	customers := eval.Customers{Known: seed.Vocabulary(), Longest: seed.LongestValues()}

	startedAt := time.Now()
	fmt.Printf("model %s, %d repeats, %s\n\n", name, options.Repeats, startedAt.UTC().Format(time.RFC3339))
	if err := eval.RunSafety(ctx, eval.SafetyModels{Audience: audienceModel, Text: textModel}, customers, options, os.Stdout); err != nil {
		return err
	}
	fmt.Printf("\naudience: %s\ntext: %s\n%s\n", audienceUsage, textUsage, time.Since(startedAt).Round(time.Second))
	return nil
}

func runEdits(ctx context.Context, options eval.Options) error {
	usage := &tokens{}
	model, name := newModel(config.LoadLLM(os.Getenv), usage, slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	customers := eval.Customers{Known: seed.Vocabulary(), Longest: seed.LongestValues()}

	startedAt := time.Now()
	fmt.Printf("model %s, %d repeats, %s\n\n", name, options.Repeats, startedAt.UTC().Format(time.RFC3339))
	if err := eval.RunEdits(ctx, model, customers, options, os.Stdout); err != nil {
		return err
	}
	fmt.Printf("\n%s, %s\n", usage, time.Since(startedAt).Round(time.Second))
	return nil
}

func newModel(cfg config.LLM, usage *tokens, logger *slog.Logger) (testedModel, string) {
	if cfg.AnthropicAPIKey == "" {
		return mock.Model{}, "mock (set ANTHROPIC_API_KEY to ask Claude)"
	}
	return claude.New(cfg.AnthropicAPIKey, cfg.AnthropicModel, usage, logger), cfg.AnthropicModel
}

// testedModel can be asked by every kind of eval.
type testedModel interface {
	eval.Model
	eval.EditingModel
}

// tokens adds up what the eval costs.
type tokens struct{ answers, input, output atomic.Int64 }

func (t *tokens) AddTokens(input, output int64) {
	t.answers.Add(1)
	t.input.Add(input)
	t.output.Add(output)
}

func (t *tokens) String() string {
	return fmt.Sprintf("%d answers, %d input and %d output tokens", t.answers.Load(), t.input.Load(), t.output.Load())
}
