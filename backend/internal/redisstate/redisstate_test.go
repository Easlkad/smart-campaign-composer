package redisstate

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"smart-campaign-composer/internal/delivery"
)

func newTestClient(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR is not set")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { client.Close() })
	if err := client.FlushDB(t.Context()).Err(); err != nil {
		t.Fatalf("empty the test redis: %v", err)
	}
	return client
}

func TestReservedPlacesNeverOverlap(t *testing.T) {
	client := newTestClient(t)
	const workers, reservations = 5, 10

	// Every worker has its own limiter, like separate processes.
	var mutex sync.Mutex
	var longest time.Duration
	var group sync.WaitGroup
	startedAt := time.Now()
	for range workers {
		limiter := NewLimiter(client, 100)
		group.Go(func() {
			for range reservations {
				wait, err := limiter.Reserve(t.Context(), delivery.SMS, 10)
				if err != nil {
					t.Error(err)
				}
				mutex.Lock()
				longest = max(longest, wait)
				mutex.Unlock()
			}
		})
	}
	group.Wait()

	// 50 reservations of 100ms: the last one starts 4.9s after the first. That
	// one waits, because an empty Redis may have lost earlier reservations.
	want := pauseAfterLoss + 4900*time.Millisecond
	if passed := time.Since(startedAt); longest > want || longest < want-passed {
		t.Errorf("got a longest wait of %s, want %s minus up to %s", longest, want, passed)
	}
	if wait, err := NewLimiter(client, 100).Reserve(t.Context(), delivery.Email, 1); err != nil || wait != pauseAfterLoss {
		t.Errorf("the other channel waits %s, error %v", wait, err)
	}
}

func TestALimiterThatLostItsDataIsCareful(t *testing.T) {
	client := newTestClient(t)
	limiter := NewLimiter(client, 100)
	reserve := func() time.Duration {
		t.Helper()
		wait, err := limiter.ReserveAgain(t.Context(), delivery.SMS)
		if err != nil {
			t.Fatal(err)
		}
		return wait
	}

	// After a long time without messages nobody has to wait.
	if err := client.Set(t.Context(), "rate:sms", time.Now().Add(-time.Hour).UnixMicro(), 0).Err(); err != nil {
		t.Fatal(err)
	}
	if wait := reserve(); wait != 0 {
		t.Errorf("waited %s after an hour without messages", wait)
	}
	if left := client.TTL(t.Context(), "rate:sms").Val(); left != -1 {
		t.Errorf("the place expires after %s, which would look like lost data", left)
	}

	if err := client.FlushDB(t.Context()).Err(); err != nil {
		t.Fatal(err)
	}
	if wait := reserve(); wait != pauseAfterLoss {
		t.Errorf("waited %s after the loss, want %s", wait, pauseAfterLoss)
	}
}

func TestBreaker(t *testing.T) {
	settings := BreakerSettings{
		Failures: 3, FirstPause: 100 * time.Millisecond, LongestPause: 300 * time.Millisecond, ProbeTimeout: time.Minute,
	}
	breaker := NewBreaker(newTestClient(t), settings)
	report := func(healthy bool, retryAfter time.Duration) time.Duration {
		t.Helper()
		pause, err := breaker.Report(t.Context(), delivery.SMS, healthy, retryAfter)
		if err != nil {
			t.Fatal(err)
		}
		return pause
	}
	allow := func() delivery.Permit {
		t.Helper()
		permit, err := breaker.Allow(t.Context(), delivery.SMS)
		if err != nil {
			t.Fatal(err)
		}
		return permit
	}
	expectPause := func(got, want time.Duration) {
		t.Helper()
		if got != want {
			t.Fatalf("got a pause of %s, want %s", got, want)
		}
	}

	// A success in between starts the count again.
	for _, healthy := range []bool{false, false, true, false, false} {
		expectPause(report(healthy, 0), 0)
	}
	if permit := allow(); permit != (delivery.Permit{}) {
		t.Fatalf("got %+v before the channel has failed", permit)
	}

	expectPause(report(false, 0), 100*time.Millisecond)
	expectPause(report(false, 0), 0) // Was on its way before the stop.
	expectPause(report(true, 0), 0)
	if permit := allow(); permit.Wait == 0 {
		t.Fatal("the channel was not stopped")
	}

	time.Sleep(120 * time.Millisecond)
	if permit := allow(); permit != (delivery.Permit{Probe: true}) {
		t.Fatalf("got %+v, want a probe", permit)
	}
	if permit := allow(); permit.Wait == 0 {
		t.Fatal("a second probe was allowed")
	}
	if err := breaker.ReturnProbe(t.Context(), delivery.SMS); err != nil {
		t.Fatal(err)
	}
	if permit := allow(); !permit.Probe {
		t.Fatalf("got %+v after the probe was returned, want another one", permit)
	}
	expectPause(report(false, 0), 200*time.Millisecond)

	time.Sleep(220 * time.Millisecond)
	allow()
	expectPause(report(false, 400*time.Millisecond), 400*time.Millisecond) // The provider asks for more.

	time.Sleep(420 * time.Millisecond)
	allow()
	expectPause(report(true, 0), 0)
	if permit := allow(); permit != (delivery.Permit{}) {
		t.Errorf("got %+v after a successful probe", permit)
	}
	if err := breaker.ReturnProbe(t.Context(), delivery.SMS); err != nil {
		t.Fatal(err)
	}
	if permit := allow(); permit != (delivery.Permit{}) {
		t.Errorf("got %+v after a late return", permit)
	}
}
