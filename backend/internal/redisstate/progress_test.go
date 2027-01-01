package redisstate

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"smart-campaign-composer/internal/campaign"
)

// countingSource reports how often it was asked as the number of sent sms.
type countingSource struct {
	calls atomic.Int32
	err   error
	// slow is how long a count lasts.
	slow time.Duration
}

func (s *countingSource) Progress(context.Context, string) (campaign.Progress, error) {
	calls := s.calls.Add(1)
	time.Sleep(s.slow)
	return campaign.Progress{SMS: campaign.ChannelProgress{Sent: int(calls)}}, s.err
}

func newCache(client *redis.Client, source ProgressSource) *ProgressCache {
	return NewProgressCache(client, source, slog.New(slog.DiscardHandler))
}

func readSent(t *testing.T, cache *ProgressCache) int {
	t.Helper()
	progress, err := cache.Progress(t.Context(), "a")
	if err != nil {
		t.Error(err)
	}
	return progress.SMS.Sent
}

func TestViewersShareOneCount(t *testing.T) {
	client := newTestClient(t)
	source := &countingSource{}
	readSent(t, newCache(client, source))

	// Every viewer has its own cache, like separate api processes.
	var viewers sync.WaitGroup
	for range 50 {
		cache := newCache(client, source)
		viewers.Go(func() { readSent(t, cache) })
	}
	viewers.Wait()
	if calls := source.calls.Load(); calls != 1 {
		t.Errorf("counted %d times, want once", calls)
	}

	time.Sleep(progressFresh + 50*time.Millisecond)
	if sent := readSent(t, newCache(client, source)); sent != 2 {
		t.Errorf("got the numbers of count %d, want new ones", sent)
	}
}

func TestTheFirstViewersShareOneCount(t *testing.T) {
	client := newTestClient(t)
	source := &countingSource{slow: 200 * time.Millisecond}
	var viewers sync.WaitGroup
	for range 50 {
		cache := newCache(client, source)
		viewers.Go(func() {
			if sent := readSent(t, cache); sent != 1 {
				t.Errorf("got the numbers of count %d", sent)
			}
		})
	}
	viewers.Wait()
	if calls := source.calls.Load(); calls != 1 {
		t.Errorf("counted %d times, want once", calls)
	}
}

func TestProgressErrorsAreNotCached(t *testing.T) {
	cache := newCache(newTestClient(t), &countingSource{err: campaign.ErrNotFound})
	for range 2 {
		if _, err := cache.Progress(t.Context(), "a"); !errors.Is(err, campaign.ErrNotFound) {
			t.Errorf("got error %v, want %v", err, campaign.ErrNotFound)
		}
	}
}

func TestProgressWithoutRedis(t *testing.T) {
	client := NewClient("127.0.0.1:1")
	defer client.Close()
	if sent := readSent(t, newCache(client, &countingSource{})); sent != 1 {
		t.Errorf("got count %d, want 1", sent)
	}
}

func TestNumbersAreForgottenSoon(t *testing.T) {
	client := newTestClient(t)
	readSent(t, newCache(client, &countingSource{}))
	if left := client.PTTL(t.Context(), progressKey("a")).Val(); left <= progressFresh || left > 3*time.Second {
		t.Errorf("the numbers are kept for %s", left)
	}
}

func TestAViewerDoesNotWaitForeverForACount(t *testing.T) {
	client := newTestClient(t)
	// An api process took the count and disappeared.
	if err := client.Set(t.Context(), freshKey("a"), 1, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	startedAt := time.Now()
	readSent(t, newCache(client, &countingSource{}))
	if waited := time.Since(startedAt); waited > longestCount+time.Second {
		t.Errorf("waited %s", waited)
	}
}
