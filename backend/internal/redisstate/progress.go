package redisstate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"smart-campaign-composer/internal/campaign"
)

const (
	// progressFresh is a little less than the second between two updates of
	// a viewer, who would otherwise often see the same numbers twice.
	progressFresh = 900 * time.Millisecond
	progressKept  = time.Minute
)

// ProgressSource counts the messages, which is slow for a large campaign.
type ProgressSource interface {
	Progress(ctx context.Context, id string) (campaign.Progress, error)
}

// ProgressCache lets all viewers of a campaign share one count per second,
// also when they are connected to different api processes.
type ProgressCache struct {
	client *redis.Client
	source ProgressSource
	logger *slog.Logger
}

func NewProgressCache(client *redis.Client, source ProgressSource, logger *slog.Logger) *ProgressCache {
	return &ProgressCache{client: client, source: source, logger: logger}
}

// Progress works without Redis too, it is only slower then.
func (c *ProgressCache) Progress(ctx context.Context, id string) (campaign.Progress, error) {
	cached, found, err := c.read(ctx, id)
	if err != nil {
		c.logger.WarnContext(ctx, "progress is not cached", "error", err)
		return c.source.Progress(ctx, id)
	}
	if found {
		return cached, nil
	}

	counted, err := c.source.Progress(ctx, id)
	if err != nil {
		return campaign.Progress{}, err
	}
	if err := c.save(ctx, id, counted); err != nil {
		c.logger.WarnContext(ctx, "progress is not cached", "error", err)
	}
	return counted, nil
}

// read finds nothing for the first caller after the numbers have become old.
// That caller counts again, while the others still get the old numbers.
func (c *ProgressCache) read(ctx context.Context, id string) (campaign.Progress, bool, error) {
	mustCount, err := c.client.SetNX(ctx, "progress:fresh:"+id, 1, progressFresh).Result()
	if err != nil {
		return campaign.Progress{}, false, fmt.Errorf("check progress age: %w", err)
	}
	if mustCount {
		return campaign.Progress{}, false, nil
	}

	encoded, err := c.client.Get(ctx, progressKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		// The very first count is still running.
		return campaign.Progress{}, false, nil
	}
	if err != nil {
		return campaign.Progress{}, false, fmt.Errorf("read progress: %w", err)
	}
	var progress campaign.Progress
	if err := json.Unmarshal(encoded, &progress); err != nil {
		return campaign.Progress{}, false, fmt.Errorf("decode progress: %w", err)
	}
	return progress, true, nil
}

func (c *ProgressCache) save(ctx context.Context, id string, progress campaign.Progress) error {
	encoded, err := json.Marshal(progress)
	if err != nil {
		return fmt.Errorf("encode progress: %w", err)
	}
	if err := c.client.Set(ctx, progressKey(id), encoded, progressKept).Err(); err != nil {
		return fmt.Errorf("save progress: %w", err)
	}
	return nil
}

func progressKey(id string) string { return "progress:" + id }
