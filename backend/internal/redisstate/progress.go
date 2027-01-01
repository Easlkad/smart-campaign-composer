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
	// progressKept covers the time of a count. Later, old numbers would only
	// mislead somebody who comes back.
	progressKept = 3 * time.Second
	// longestCount is how long a viewer waits for the count of somebody else.
	longestCount       = 2 * time.Second
	countCheckInterval = 50 * time.Millisecond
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
	for waitUntil := time.Now().Add(longestCount); time.Now().Before(waitUntil); {
		mustCount, err := c.client.SetNX(ctx, freshKey(id), 1, progressFresh).Result()
		if err != nil {
			c.logger.WarnContext(ctx, "progress is not cached", "error", err)
			break
		}
		if mustCount {
			return c.count(ctx, id)
		}
		// Somebody else counts or has just done it. Until the new numbers are
		// there, the ones from before are good enough.
		progress, found, err := c.read(ctx, id)
		if err != nil {
			c.logger.WarnContext(ctx, "progress is not cached", "error", err)
			break
		}
		if found {
			return progress, nil
		}
		select {
		case <-ctx.Done():
			return campaign.Progress{}, ctx.Err()
		case <-time.After(countCheckInterval):
		}
	}
	return c.source.Progress(ctx, id)
}

// count lets somebody else try at once when it fails.
func (c *ProgressCache) count(ctx context.Context, id string) (campaign.Progress, error) {
	counted, err := c.source.Progress(ctx, id)
	if err != nil {
		// A viewer who has left must not make the others wait.
		c.client.Del(context.WithoutCancel(ctx), freshKey(id))
		return campaign.Progress{}, err
	}
	if err := c.save(ctx, id, counted); err != nil {
		c.logger.WarnContext(ctx, "progress is not cached", "error", err)
	}
	return counted, nil
}

func (c *ProgressCache) read(ctx context.Context, id string) (campaign.Progress, bool, error) {
	encoded, err := c.client.Get(ctx, progressKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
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

func freshKey(id string) string { return "progress:fresh:" + id }

func progressKey(id string) string { return "progress:" + id }
