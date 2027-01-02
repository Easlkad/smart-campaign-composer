package redisstate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"smart-campaign-composer/internal/compose"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/segment"
)

const (
	// contentFactsKept also limits the age when the customers were changed
	// without ForgetCustomers.
	contentFactsKept = time.Minute
	// customersVersion is a part of every key. A higher one leaves all facts
	// behind at once, and they expire.
	customersVersion = "customers:version"
)

// ContentFacts remembers for a minute what the check of a text needs to know
// about the customers. The check runs after every pause in typing, almost
// always for the same rule. Editors who need the same facts at the same time
// share one question to the database. The approval asks the database itself.
type ContentFacts struct {
	client *redis.Client
	source compose.ContentStore
	logger *slog.Logger
	loads  sharedLoads
}

func NewContentFacts(client *redis.Client, source compose.ContentStore, logger *slog.Logger) *ContentFacts {
	return &ContentFacts{client: client, source: source, logger: logger}
}

func (f *ContentFacts) Vocabulary(ctx context.Context) (segment.Vocabulary, error) {
	return remember(ctx, f, "vocabulary", func(ctx context.Context) (segment.Vocabulary, error) {
		return f.source.Vocabulary(ctx)
	})
}

func (f *ContentFacts) LongestValues(ctx context.Context, rule segment.Rule) (content.Recipient, error) {
	key, err := ruleKey("longest", rule)
	if err != nil {
		return content.Recipient{}, err
	}
	return remember(ctx, f, key, func(ctx context.Context) (content.Recipient, error) {
		return f.source.LongestValues(ctx, rule)
	})
}

func (f *ContentFacts) SampleRecipients(
	ctx context.Context, rule segment.Rule, readers content.Readers, limit int,
) ([]content.Recipient, error) {
	key, err := ruleKey(fmt.Sprintf("samples:%s:%d", readersKey(readers), limit), rule)
	if err != nil {
		return nil, err
	}
	return remember(ctx, f, key, func(ctx context.Context) ([]content.Recipient, error) {
		return f.source.SampleRecipients(ctx, rule, readers, limit)
	})
}

func (f *ContentFacts) HasReaders(ctx context.Context, rule segment.Rule, readers content.Readers) (bool, error) {
	key, err := ruleKey("readers:"+readersKey(readers), rule)
	if err != nil {
		return false, err
	}
	return remember(ctx, f, key, func(ctx context.Context) (bool, error) {
		return f.source.HasReaders(ctx, rule, readers)
	})
}

func readersKey(readers content.Readers) string {
	return readers.Language + ":" + readers.MainLanguage + ":" + strings.Join(readers.Languages, ",")
}

// ForgetCustomers makes every api process read the customers again. Call it
// after the change is saved.
func ForgetCustomers(ctx context.Context, client *redis.Client) error {
	if err := client.Incr(ctx, customersVersion).Err(); err != nil {
		return fmt.Errorf("forget customers: %w", err)
	}
	return nil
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
func remember[T any](ctx context.Context, f *ContentFacts, key string, load func(context.Context) (T, error)) (T, error) {
	// The version is read before the customers. So when they change meanwhile,
	// the old facts are saved under the old version, where nobody looks. For the
	// same reason, nobody joins a load that began before the change.
	version, err := f.client.Get(ctx, customersVersion).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		f.logger.WarnContext(ctx, "content facts are not cached", "error", err)
		return shareLoad(ctx, f, key, load)
	}
	key = "facts:" + version + ":" + key
	return shareLoad(ctx, f, key, func(ctx context.Context) (T, error) {
		return readOrLoad(ctx, f, key, load)
	})
}

func shareLoad[T any](ctx context.Context, f *ContentFacts, key string, load func(context.Context) (T, error)) (T, error) {
	shared, err := f.loads.do(ctx, key, func(ctx context.Context) (any, error) { return load(ctx) })
	if err != nil {
		var nothing T
		return nothing, err
	}
	return shared.(T), nil
}

func readOrLoad[T any](ctx context.Context, f *ContentFacts, key string, load func(context.Context) (T, error)) (T, error) {
	var value T
	encoded, err := f.client.Get(ctx, key).Bytes()
	if err == nil && json.Unmarshal(encoded, &value) == nil {
		return value, nil
	}
	if err != nil && !errors.Is(err, redis.Nil) {
		f.logger.WarnContext(ctx, "content facts are not cached", "error", err)
		return load(ctx)
	}

	value, err = load(ctx)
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
