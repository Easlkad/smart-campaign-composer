package redisstate

import (
	"context"
	"fmt"
	"os"
	"slices"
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

// forget makes a channel look as if nothing was sent for a long time.
func forget(t *testing.T, client *redis.Client, channels ...delivery.Channel) {
	t.Helper()
	for _, channel := range channels {
		longAgo := time.Now().Add(-time.Hour).UnixMicro()
		if err := client.Set(t.Context(), "rate:"+string(channel), longAgo, 0).Err(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReservedPlacesNeverOverlap(t *testing.T) {
	client := newTestClient(t)
	forget(t, client, delivery.SMS, delivery.Email)
	const workers = 20

	// Every worker has its own limiter, like separate processes.
	var mutex sync.Mutex
	var waits []time.Duration
	var refused int
	var group sync.WaitGroup
	startedAt := time.Now()
	for range workers {
		limiter := NewLimiter(client, 100)
		group.Go(func() {
			booking, err := limiter.Reserve(t.Context(), delivery.SMS, 10)
			if err != nil {
				t.Error(err)
			}
			mutex.Lock()
			defer mutex.Unlock()
			if booking.Booked {
				waits = append(waits, booking.Wait)
			} else {
				refused++
			}
		})
	}
	group.Wait()
	passed := time.Since(startedAt)

	// Each booking takes 100ms, so eight fit into the 870ms ahead. The end of
	// these moves on while the workers ask, which may make room for more.
	fewest := int(longestBooking / (100 * time.Millisecond))
	most := int((longestBooking + passed) / (100 * time.Millisecond))
	if len(waits) < fewest || len(waits) > most || len(waits)+refused != workers {
		t.Errorf("booked %d and refused %d in %s, want %d to %d booked", len(waits), refused, passed, fewest, most)
	}
	slices.Sort(waits)
	for i, wait := range waits {
		if want := time.Duration(i) * 100 * time.Millisecond; wait > want || wait < want-passed {
			t.Errorf("booking %d waits %s, want %s minus up to %s", i, wait, want, passed)
		}
	}
	if booking, err := NewLimiter(client, 100).Reserve(t.Context(), delivery.Email, 1); err != nil || booking != (delivery.Booking{Booked: true}) {
		t.Errorf("the other channel got %+v, error %v", booking, err)
	}
}

func TestALimiterThatLostItsDataIsCareful(t *testing.T) {
	client := newTestClient(t)
	limiter := NewLimiter(client, 100)
	booking, err := limiter.ReserveAgain(t.Context(), delivery.SMS)
	if want := pauseAfterLoss + 10*time.Millisecond - longestBooking; err != nil || booking != (delivery.Booking{Wait: want}) {
		t.Errorf("got %+v, error %v, want to ask again after %s", booking, err, want)
	}
	if left := client.TTL(t.Context(), "rate:sms").Val(); left != -1 {
		t.Errorf("the place expires after %s, which would look like lost data", left)
	}
}

// Everybody books as much as possible, and Redis loses the data twice.
func TestAnyNumberOfWorkersSurvivesALoss(t *testing.T) {
	client := newTestClient(t)
	const perSecond, runFor = 95, 7 * time.Second
	var group sync.WaitGroup
	for _, workers := range []int{1, 2, 9, 10, 20, 50} {
		channel := delivery.Channel(fmt.Sprintf("with-%d", workers))
		forget(t, client, channel)
		group.Go(func() {
			sent := sendThroughLosses(t, client, channel, workers, perSecond, runFor)
			first, busiest := 0, 0
			for i := range sent {
				for sent[i].Sub(sent[first]) >= time.Second {
					first++
				}
				busiest = max(busiest, i-first+1)
			}
			if busiest > 100 {
				t.Errorf("%d workers sent %d messages within one second", workers, busiest)
			}
			if len(sent) < perSecond {
				t.Errorf("%d workers sent only %d messages", workers, len(sent))
			}
		})
	}
	group.Wait()
}

// sendThroughLosses returns when each message leaves, in order. A worker books
// its next places while the last ones are still ahead.
func sendThroughLosses(
	t *testing.T, client *redis.Client, channel delivery.Channel, workers, perSecond int, runFor time.Duration,
) []time.Time {
	ctx, cancel := context.WithTimeout(t.Context(), runFor)
	defer cancel()
	var mutex sync.Mutex
	var sent []time.Time
	var group sync.WaitGroup
	for range workers {
		limiter := NewLimiter(client, perSecond)
		group.Go(func() {
			for ctx.Err() == nil {
				asked := time.Now()
				booking, err := limiter.Reserve(ctx, channel, 10)
				answered := time.Now()
				if err != nil {
					return
				}
				if booking.Booked {
					// A worker does not use places when the answer took too long.
					if answered.Sub(asked) > delivery.TurnTolerance {
						continue
					}
					mutex.Lock()
					for place := range 10 {
						sent = append(sent, answered.Add(booking.Wait+time.Duration(place)*time.Second/time.Duration(perSecond)))
					}
					mutex.Unlock()
				} else {
					time.Sleep(booking.Wait)
				}
			}
		})
	}
	for range 2 {
		time.Sleep(runFor / 3)
		if err := client.Del(ctx, "rate:"+string(channel)).Err(); err != nil {
			t.Error(err)
		}
	}
	group.Wait()
	slices.SortFunc(sent, time.Time.Compare)
	return sent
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
