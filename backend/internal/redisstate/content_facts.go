package redisstate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

const contentFactsKept = time.Minute

// ContentFacts remembers for a minute what the check of a text needs to know
// about the customers. The check runs after every pause in typing, almost
// always for the same rule. The approval asks the database itself.
type ContentFacts struct {
	client *redis.Client
	source compose.ContentStore
	logger *slog.Logger
}

func NewContentFacts(client *redis.Client, source compose.ContentStore, logger *slog.Logger) *ContentFacts {
	return &ContentFacts{client: client, source: source, logger: logger}
}

func (f *ContentFacts) Vocabulary(ctx context.Context) (segment.Vocabulary, error) {
	return remember(ctx, f, "vocabulary", func() (segment.Vocabulary, error) {
		return f.source.Vocabulary(ctx)
	})
}

func (f *ContentFacts) LongestValues(ctx context.Context, rule segment.Rule) (content.Recipient, error) {
	key, err := ruleKey("longest", rule)
	if err != nil {
		return content.Recipient{}, err
	}
	return remember(ctx, f, key, func() (content.Recipient, error) {
		return f.source.LongestValues(ctx, rule)
	})
}

func (f *ContentFacts) SampleRecipients(
	ctx context.Context, rule segment.Rule, readers content.Readers, limit int,
) ([]content.Recipient, error) {
	key, err := ruleKey(fmt.Sprintf("samples:%s:%s:%d", readers.Language, readers.MainLanguage, limit), rule)
	if err != nil {
		return nil, err
	}
	return remember(ctx, f, key, func() ([]content.Recipient, error) {
		return f.source.SampleRecipients(ctx, rule, readers, limit)
	})
}

func ruleKey(kind string, rule segment.Rule) (string, error) {
	encoded, err := json.Marshal(rule)
	if err != nil {
		return "", fmt.Errorf("encode rule: %w", err)
	}
	hash := sha256.Sum256(encoded)
	return kind + ":" + hex.EncodeToString(hash[:]), nil
}

// remember works without Redis too, it is only slower then.
func remember[T any](ctx context.Context, f *ContentFacts, key string, load func() (T, error)) (T, error) {
	var value T
	encoded, err := f.client.Get(ctx, key).Bytes()
	if err == nil && json.Unmarshal(encoded, &value) == nil {
		return value, nil
	}
	if err != nil && !errors.Is(err, redis.Nil) {
		f.logger.WarnContext(ctx, "content facts are not cached", "error", err)
		return load()
	}

	value, err = load()
	if err != nil {
		return value, err
	}
	encoded, err = json.Marshal(value)
	if err != nil {
		return value, fmt.Errorf("encode content facts: %w", err)
	}
	if err := f.client.Set(ctx, key, encoded, contentFactsKept).Err(); err != nil {
		f.logger.WarnContext(ctx, "content facts are not cached", "error", err)
	}
	return value, nil
}
