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
		"in time":                     {slow: TurnTolerance, wantSent: 1},
		"a little too late":           {slow: TurnTolerance + time.Millisecond, wantAgain: 1, wantSent: 1},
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

func (limiterFailingLater) ReserveAgain(context.Context, Channel) (Booking, error) {
	return Booking{}, errors.New("redis is down")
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

// timeline follows the rules of the limiter in Redis, and can lose its data.
type timeline struct {
	fakeGate
	mutex    sync.Mutex
	free     map[Channel]time.Time
	interval time.Duration
}

func (l *timeline) Reserve(_ context.Context, channel Channel, places int) (Booking, error) {
	const pauseAfterLoss, longestBooking = 2 * time.Second, 870 * time.Millisecond
	l.mutex.Lock()
	defer l.mutex.Unlock()
	now := time.Now()
	start, known := l.free[channel]
	if !known {
		start = now.Add(pauseAfterLoss)
		l.free[channel] = start
	}
	if start.Before(now) {
		start = now
	}
	end := start.Add(time.Duration(places) * l.interval)
	if tooFar := end.Sub(now) - longestBooking; tooFar > 0 {
		return Booking{Wait: tooFar}, nil
	}
	l.free[channel] = end
	return Booking{Booked: true, Wait: start.Sub(now)}, nil
}

func (l *timeline) ReserveAgain(ctx context.Context, channel Channel) (Booking, error) {
	return l.Reserve(ctx, channel, 1)
}

func (l *timeline) loseData() {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	clear(l.free)
}

// stumblingQueue is slow for everybody at the same time, for 0.5 of 3 seconds,
// and sometimes for a single worker.
type stumblingQueue struct {
	*fakeQueue
	startedAt time.Time
}

const stumblePeriod, stumbleTime = 3 * time.Second, 500 * time.Millisecond

func (q stumblingQueue) Claim(ctx context.Context, channel Channel, limit int) (Batch, error) {
	if phase := time.Since(q.startedAt) % stumblePeriod; phase < stumbleTime {
		sleep(ctx, stumbleTime-phase)
	} else if rand.IntN(10) == 0 {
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

func (a *arrivals) busiestSecond() int {
	first, busiest := 0, 0
	for i, arrival := range a.times {
		for arrival.Sub(a.times[first]) >= time.Second {
			first++
		}
		busiest = max(busiest, i-first+1)
	}
	return busiest
}

// The limiter loses its data just when the database answers everybody again.
func TestNoSecondHasTooManyMessagesWithAnyNumberOfWorkers(t *testing.T) {
	const perSecond, providerLimit, minutes = 95, 100, 2
	for _, workers := range []int{1, 2, 3, 5, 9, 10, 20, 50} {
		t.Run(fmt.Sprint(workers), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var messages []Message
				for i := range perSecond * 60 * minutes {
					message := messagesWithSMS("a")[0]
					message.ID = fmt.Sprint(i)
					messages = append(messages, message)
				}
				queue := stumblingQueue{&fakeQueue{waiting: messages, results: map[string]Result{}}, time.Now()}
				limiter := &timeline{free: map[Channel]time.Time{}, interval: time.Second / perSecond}
				provider := &arrivals{}
				ctx, cancel := context.WithTimeout(t.Context(), minutes*time.Minute)
				defer cancel()

				var group sync.WaitGroup
				for range workers {
					worker := NewWorker(queue, provider, limiter, limiter, Options{MessagesPerSecond: perSecond}, slog.New(slog.DiscardHandler))
					group.Go(func() { worker.Run(ctx) })
				}
				group.Go(func() {
					for range minutes * 2 {
						sleep(ctx, 9*stumblePeriod+stumbleTime)
						limiter.loseData()
						sleep(ctx, stumblePeriod-stumbleTime)
					}
				})
				group.Wait()

				if busiest := provider.busiestSecond(); busiest > providerLimit {
					t.Errorf("%d messages within one second", busiest)
				}
				if perSecond := len(provider.times) / (60 * minutes); perSecond < 35 {
					t.Errorf("only %d messages per second", perSecond)
				}
			})
		})
	}
}

func TestAWorkerAsksAgainWhenTooMuchIsBooked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limiter := &timeline{free: map[Channel]time.Time{SMS: time.Now().Add(5 * time.Second)}, interval: 10 * time.Millisecond}
		queue := &fakeQueue{waiting: messagesWithSMS("a"), results: map[string]Result{}}
		provider := &arrivals{}
		gate := fakeGate{permit: Permit{Probe: true}, returned: &atomic.Int32{}}
		startedAt := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), 5100*time.Millisecond)
		defer cancel()
		NewWorker(queue, provider, limiter, gate, Options{MessagesPerSecond: 100}, slog.New(slog.DiscardHandler)).Run(ctx)
		if len(provider.times) != 1 || provider.times[0].Sub(startedAt) != 5*time.Second {
			t.Errorf("sent at %v, want once after 5s", provider.times)
		}
		if gate.returned.Load() == 0 {
			t.Error("a probe that waits for a place would block the channel")
		}
	})
}
