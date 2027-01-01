package delivery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestALateMessageWaitsForAnotherTurn(t *testing.T) {
	for name, tt := range map[string]struct {
		slow        time.Duration
		wantAgain   int32
		wantSent    int
		wantDelayed bool
	}{
		"in time":                     {slow: turnTolerance, wantSent: 1},
		"a little too late":           {slow: turnTolerance + time.Millisecond, wantAgain: 1, wantSent: 1},
		"the consent check is recent": {slow: maxCheckAge - 100*time.Millisecond, wantAgain: 1, wantSent: 1},
		"the consent check is old":    {slow: maxCheckAge - 99*time.Millisecond, wantAgain: 1, wantDelayed: true},
		"much too late":               {slow: 4 * time.Second, wantDelayed: true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				queue := &fakeQueue{waiting: messagesWithSMS("a"), results: map[string]Result{}, slow: tt.slow}
				provider := &fakeProvider{outcome: Outcome{Kind: Delivered}}
				gate := fakeGate{again: &atomic.Int32{}, returned: &atomic.Int32{}}
				ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
				defer cancel()
				NewWorker(queue, provider, gate, gate, Options{MessagesPerSecond: 100}, slog.New(slog.DiscardHandler)).Run(ctx)

				if provider.sent() != tt.wantSent || gate.again.Load() != tt.wantAgain {
					t.Errorf("sent %d after %d more turns, want %d after %d", provider.sent(), gate.again.Load(), tt.wantSent, tt.wantAgain)
				}
				if delayed := queue.results["a"] == (Result{Status: Pending, Reason: ReasonDelayed}); delayed != tt.wantDelayed {
					t.Errorf("got %+v", queue.results["a"])
				}
				if tt.wantDelayed && gate.returned.Load() != 1 {
					t.Error("a probe for this message would block the channel")
				}
			})
		})
	}
}

// limiterFailingLater loses Redis after the first booking.
type limiterFailingLater struct{ fakeGate }

func (limiterFailingLater) ReserveAgain(context.Context, Channel) (time.Duration, error) {
	return 0, errors.New("redis is down")
}

func TestALateMessageIsNotSentWithoutTheLimiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := &fakeQueue{waiting: messagesWithSMS("a"), results: map[string]Result{}, slow: 100 * time.Millisecond}
		provider := &fakeProvider{}
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		NewWorker(queue, provider, limiterFailingLater{}, fakeGate{}, Options{MessagesPerSecond: 100}, slog.New(slog.DiscardHandler)).Run(ctx)
		if provider.sent() != 0 || queue.results["a"].Reason != ReasonDelayed {
			t.Errorf("sent %d, got %+v", provider.sent(), queue.results["a"])
		}
	})
}

// A worker that is done with a message in time can never meet the one that
// takes over after the lease.
func TestTheLeaseIsLongerThanAllWorkOnAMessage(t *testing.T) {
	if longest := maxCheckAge + SendTimeout + queueTimeout; longest >= Lease {
		t.Errorf("a message can take %s, but its lease ends after %s", longest, Lease)
	}
}

// timeline is the limiter of Redis without Redis.
type timeline struct {
	fakeGate
	mutex    sync.Mutex
	free     map[Channel]time.Time
	interval time.Duration
}

func (l *timeline) Reserve(_ context.Context, channel Channel, places int) (time.Duration, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	start := l.free[channel]
	if now := time.Now(); start.Before(now) {
		start = now
	}
	l.free[channel] = start.Add(time.Duration(places) * l.interval)
	return time.Until(start), nil
}

func (l *timeline) ReserveAgain(ctx context.Context, channel Channel) (time.Duration, error) {
	return l.Reserve(ctx, channel, 1)
}

// stumblingQueue is sometimes slow, each time differently.
type stumblingQueue struct{ *fakeQueue }

func (q stumblingQueue) Claim(ctx context.Context, channel Channel, limit int) (Batch, error) {
	if rand.IntN(4) == 0 {
		sleep(ctx, rand.N(1500*time.Millisecond))
	}
	return q.fakeQueue.Claim(ctx, channel, limit)
}

type arrivals struct {
	mutex sync.Mutex
	times []time.Time
}

func (a *arrivals) Send(context.Context, Letter) Outcome {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	a.times = append(a.times, time.Now())
	return Outcome{Kind: Delivered}
}

func TestNoSecondHasTooManyMessagesWhateverIsSlow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const perSecond, providerLimit = 95, 100
		var messages []Message
		for i := range 3000 {
			message := messagesWithSMS("a")[0]
			message.ID = fmt.Sprint(i)
			messages = append(messages, message)
		}
		queue := stumblingQueue{&fakeQueue{waiting: messages, results: map[string]Result{}}}
		limiter := &timeline{free: map[Channel]time.Time{}, interval: time.Second / perSecond}
		provider := &arrivals{}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		var workers sync.WaitGroup
		for range 3 {
			worker := NewWorker(queue, provider, limiter, limiter, Options{MessagesPerSecond: perSecond}, slog.New(slog.DiscardHandler))
			workers.Go(func() { worker.Run(ctx) })
		}
		workers.Wait()

		first, busiest := 0, 0
		for i, arrival := range provider.times {
			for arrival.Sub(provider.times[first]) >= time.Second {
				first++
			}
			busiest = max(busiest, i-first+1)
		}
		if busiest > providerLimit || len(provider.times) < 1000 {
			t.Errorf("sent %d messages, %d of them within one second", len(provider.times), busiest)
		}
	})
}
