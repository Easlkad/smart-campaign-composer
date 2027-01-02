package delivery

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"smart-campaign-composer/internal/content"
)

// fakeQueue holds the sms messages of a test.
type fakeQueue struct {
	mutex   sync.Mutex
	waiting []Message
	// skipping is the number of batches without a message to send.
	skipping int
	results  map[string]Result
	// counts is how often finished campaigns were counted.
	counts        int
	outcomeCounts int
	// toCancel is what each step of CancelStopped finds.
	toCancel []int
	// toPrepare is what each step of Prepare finds.
	toPrepare []int
	// stuck never answers, like a database behind a broken network.
	stuck bool
	// slow is how long taking messages lasts.
	slow time.Duration
}

func (q *fakeQueue) waitIfStuck(ctx context.Context) error {
	if !q.stuck {
		return nil
	}
	<-ctx.Done()
	return ctx.Err()
}

func (q *fakeQueue) Claim(ctx context.Context, channel Channel, limit int) (Batch, error) {
	if err := q.waitIfStuck(ctx); err != nil {
		return Batch{}, err
	}
	sleep(ctx, q.slow)
	q.mutex.Lock()
	defer q.mutex.Unlock()
	if channel != SMS {
		return Batch{}, nil
	}
	if q.skipping > 0 {
		q.skipping--
		return Batch{Skipped: []string{ReasonNoConsent}}, nil
	}
	taken := q.waiting[:min(limit, len(q.waiting))]
	q.waiting = q.waiting[len(taken):]
	return Batch{Messages: taken}, nil
}

func (q *fakeQueue) HasDue(ctx context.Context, channel Channel) (bool, error) {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	return channel == SMS && len(q.waiting)+q.skipping > 0, ctx.Err()
}

func (q *fakeQueue) Finish(ctx context.Context, message Message, result Result) error {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	q.results[message.ID] = result
	return ctx.Err()
}

func (q *fakeQueue) Recover(ctx context.Context, _ bool) (int, error) { return 0, q.waitIfStuck(ctx) }

// Steps of Prepare that fail.
const (
	noDatabase = -1
	brokenPart = -2
)

func (q *fakeQueue) Prepare(ctx context.Context) (Prepared, error) {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	if len(q.toPrepare) == 0 {
		return Prepared{}, ctx.Err()
	}
	messages := q.toPrepare[0]
	q.toPrepare = q.toPrepare[1:]
	switch messages {
	case noDatabase:
		return Prepared{}, errors.New("no database")
	case brokenPart:
		return Prepared{}, &PartError{Cause: errors.New("wrong data")}
	}
	return Prepared{Messages: messages}, ctx.Err()
}

func (q *fakeQueue) CancelStopped(ctx context.Context) (int, error) {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	if len(q.toCancel) == 0 {
		return 0, ctx.Err()
	}
	cancelled := q.toCancel[0]
	q.toCancel = q.toCancel[1:]
	return cancelled, ctx.Err()
}

func (q *fakeQueue) CountFinished(context.Context) (int, error) {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	q.counts++
	return 0, errors.New("no database")
}

func (q *fakeQueue) CountOutcomes(context.Context) (int, error) {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	q.outcomeCounts++
	return 0, errors.New("no database")
}

// fakeProvider needs a second for each message.
type fakeProvider struct {
	mutex   sync.Mutex
	letters []Letter
	outcome Outcome
}

func (p *fakeProvider) Send(ctx context.Context, letter Letter) Outcome {
	p.mutex.Lock()
	p.letters = append(p.letters, letter)
	p.mutex.Unlock()
	sleep(ctx, time.Second)
	return p.outcome
}

func (p *fakeProvider) sent() int {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	return len(p.letters)
}

type fakeGate struct {
	permit     Permit
	limiterErr error
	// Both count the calls for sms when they are set.
	reserved, returned *atomic.Int32
	// again counts the messages that missed their turn.
	again *atomic.Int32
}

func count(calls *atomic.Int32, channel Channel) {
	if calls != nil && channel == SMS {
		calls.Add(1)
	}
}

func (g fakeGate) ReturnProbe(_ context.Context, channel Channel) error {
	count(g.returned, channel)
	return nil
}

func (g fakeGate) Allow(context.Context, Channel) (Permit, error) { return g.permit, nil }

func (g fakeGate) Report(context.Context, Channel, bool, time.Duration) (time.Duration, error) {
	return 0, nil
}

func (g fakeGate) Reserve(_ context.Context, channel Channel, _ int) (Booking, error) {
	count(g.reserved, channel)
	return Booking{Booked: true, Wait: 100 * time.Millisecond}, g.limiterErr
}

func (g fakeGate) ReserveAgain(_ context.Context, channel Channel) (Booking, error) {
	count(g.again, channel)
	return Booking{Booked: true, Wait: 100 * time.Millisecond}, g.limiterErr
}

func messagesWithSMS(texts ...string) []Message {
	var messages []Message
	for i, text := range texts {
		messages = append(messages, Message{
			ID: string(rune('a' + i)), Channel: SMS, To: "1", Claims: 1,
			Content: content.Content{SMS: text}, Recipient: content.Recipient{FirstName: "Ada"},
		})
	}
	return messages
}

// runWorker stops the worker after the given time and waits for its end.
func runWorker(t *testing.T, messages []Message, gate fakeGate, runFor time.Duration) (*fakeQueue, *fakeProvider) {
	queue := &fakeQueue{waiting: messages, results: map[string]Result{}}
	provider := &fakeProvider{outcome: Outcome{Kind: Delivered}}
	worker := NewWorker(queue, provider, gate, gate, Options{MessagesPerSecond: 100}, slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithTimeout(t.Context(), runFor)
	defer cancel()
	worker.Run(ctx)
	return queue, provider
}

func TestWorkerSendsPersonalizedMessages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue, provider := runWorker(t, messagesWithSMS("Selam {{first_name}}"), fakeGate{}, 5*time.Second)

		if len(provider.letters) != 1 || provider.letters[0].Text != "Selam Ada" {
			t.Errorf("got %+v", provider.letters)
		}
		if got := queue.results["a"].Status; got != Sent {
			t.Errorf("got status %q, want %q", got, Sent)
		}
	})
}

// The provider needs a second, but the worker is stopped after 0.2 seconds.
func TestWorkerFinishesWhatItHasTaken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue, _ := runWorker(t, messagesWithSMS("a", "b", "c"), fakeGate{}, 200*time.Millisecond)

		if len(queue.results) != 3 {
			t.Errorf("got %d results, want 3", len(queue.results))
		}
	})
}

// synctest fails when a goroutine waits forever.
func TestAStuckDatabaseDoesNotHoldUpTheShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		worker := NewWorker(&fakeQueue{stuck: true}, &fakeProvider{}, fakeGate{}, fakeGate{}, Options{MessagesPerSecond: 100}, slog.New(slog.DiscardHandler))
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		worker.Run(ctx)
	})
}

func TestWorkerSendsNothingWithoutPermission(t *testing.T) {
	for name, gate := range map[string]fakeGate{
		"the channel is stopped":    {permit: Permit{Wait: time.Minute}},
		"the limit cannot be asked": {limiterErr: errors.New("redis is down")},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				queue, provider := runWorker(t, messagesWithSMS("a"), gate, 5*time.Second)
				if provider.sent() != 0 || len(queue.waiting) != 1 {
					t.Errorf("sent %d messages, %d are waiting", provider.sent(), len(queue.waiting))
				}
			})
		})
	}
}

func TestAProbeIsASingleMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, provider := runWorker(t, messagesWithSMS("a", "b", "c"), fakeGate{permit: Permit{Probe: true}}, 150*time.Millisecond)
		if provider.sent() != 1 {
			t.Errorf("sent %d messages, want 1", provider.sent())
		}
	})
}

func TestAProbeWithoutAMessageIsReturned(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := fakeGate{permit: Permit{Probe: true}, returned: &atomic.Int32{}}
		runWorker(t, nil, gate, 5*time.Second)
		if got := gate.returned.Load(); got != 1 {
			t.Errorf("returned %d probes, want 1", got)
		}
	})
}

func TestIdleWorkersBookNoPlaces(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := fakeGate{reserved: &atomic.Int32{}}
		runWorker(t, nil, gate, time.Minute)
		if got := gate.reserved.Load(); got != 1 {
			t.Errorf("booked places %d times in a minute without messages, want once", got)
		}
	})
}

func TestATextThatGrewTooLongIsNotSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tooLong := strings.Repeat("a", content.MaxSMSLength) + "{{first_name}}"
		gate := fakeGate{returned: &atomic.Int32{}}
		queue, provider := runWorker(t, messagesWithSMS(tooLong), gate, time.Second)
		if want := (Result{Status: Failed, Reason: ReasonUnfitContent}); queue.results["a"] != want || provider.sent() != 0 {
			t.Errorf("got %+v after %d requests", queue.results["a"], provider.sent())
		}
		if gate.returned.Load() != 1 {
			t.Error("a probe for this message would block the channel")
		}
	})
}

func TestLinksAreCheckedAgainRightBeforeSending(t *testing.T) {
	for name, tt := range map[string]struct {
		sms       string
		firstName string
		want      Result
	}{
		"still trusted":      {"https://magaza.example/yaz", "Can", Result{Status: Sent}},
		"no longer trusted":  {"https://eski.example/yaz", "Can", Result{Status: Failed, Reason: ReasonUntrustedLink}},
		"link in their name": {"Selam {{first_name}}", "sahte.example", Result{Status: Failed, Reason: ReasonUntrustedLink}},
	} {
		synctest.Test(t, func(t *testing.T) {
			messages := messagesWithSMS(tt.sms)
			messages[0].Recipient.FirstName = tt.firstName
			queue := &fakeQueue{waiting: messages, results: map[string]Result{}}
			provider := &fakeProvider{outcome: Outcome{Kind: Delivered}}
			gate := fakeGate{returned: &atomic.Int32{}}
			options := Options{MessagesPerSecond: 100, TrustedSites: content.Sites{"magaza.example"}}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			NewWorker(queue, provider, gate, gate, options, slog.New(slog.DiscardHandler)).Run(ctx)

			sent := 0
			if tt.want.Status == Sent {
				sent = 1
			}
			if got := queue.results["a"]; got != tt.want || int(provider.sent()) != sent || int(gate.returned.Load()) != 1-sent {
				t.Errorf("%s: got %+v after %d requests and %d returned probes", name, got, provider.sent(), gate.returned.Load())
			}
		})
	}
}

// Each of the 20 skipped batches costs its turn of 0.1 seconds. Taking them
// for an empty queue would add half a second each time.
func TestSkippedMessagesDoNotSlowDownTheOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := &fakeQueue{waiting: messagesWithSMS("a"), skipping: 20, results: map[string]Result{}}
		provider := &fakeProvider{outcome: Outcome{Kind: Delivered}}
		worker := NewWorker(queue, provider, fakeGate{}, fakeGate{}, Options{MessagesPerSecond: 100}, slog.New(slog.DiscardHandler))
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		worker.Run(ctx)
		if provider.sent() != 1 {
			t.Error("the message behind the skipped ones was not sent in time")
		}
	})
}

func TestStoppedCampaignsAreCancelledStepByStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := &fakeQueue{results: map[string]Result{}, toCancel: []int{1000, 1000, 0, 7}}
		reserved := new(atomic.Int32)
		gate := fakeGate{reserved: reserved}
		worker := NewWorker(queue, &fakeProvider{}, gate, gate, Options{MessagesPerSecond: 100}, slog.New(slog.DiscardHandler))
		ctx, cancel := context.WithTimeout(t.Context(), cancelInterval+cancelInterval/2)
		defer cancel()
		worker.Run(ctx)
		// Two steps without a pause, then one after a pause.
		if len(queue.toCancel) != 0 {
			t.Errorf("%d steps are left", len(queue.toCancel))
		}
		if reserved.Load() != 1 {
			t.Errorf("cancelling took %d turns at the limiter", reserved.Load()-1)
		}
	})
}

func TestMessagesArePreparedPartByPart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := &fakeQueue{results: map[string]Result{}, toPrepare: []int{1000, 1000, 0, 7, noDatabase, 5}}
		gate := fakeGate{reserved: new(atomic.Int32)}
		worker := NewWorker(queue, &fakeProvider{}, gate, gate, Options{MessagesPerSecond: 100}, slog.New(slog.DiscardHandler))
		ctx, cancel := context.WithTimeout(t.Context(), prepareInterval+errorPause/2)
		defer cancel()
		worker.Run(ctx)
		if len(queue.toPrepare) != 1 {
			t.Errorf("%d steps are left, want 1 behind the pause after the failure", len(queue.toPrepare))
		}

		again, cancelAgain := context.WithTimeout(t.Context(), prepareInterval)
		defer cancelAgain()
		worker.Run(again)
		if len(queue.toPrepare) != 0 {
			t.Error("the worker does not go on after a failure")
		}
	})
}

func TestABrokenPartDoesNotStopTheOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := &fakeQueue{results: map[string]Result{}, toPrepare: []int{brokenPart, 1000, brokenPart, 1000}}
		gate := fakeGate{reserved: new(atomic.Int32)}
		worker := NewWorker(queue, &fakeProvider{}, gate, gate, Options{MessagesPerSecond: 100}, slog.New(slog.DiscardHandler))
		ctx, cancel := context.WithTimeout(t.Context(), 2*prepareInterval+prepareInterval/2)
		defer cancel()
		worker.Run(ctx)
		if len(queue.toPrepare) != 0 {
			t.Errorf("%d steps are left, want only a short pause after each broken part", len(queue.toPrepare))
		}
	})
}

func TestFinishedCampaignsAreCountedAgainAfterAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := &fakeQueue{results: map[string]Result{}}
		ctx, cancel := context.WithTimeout(t.Context(), 2*countInterval+time.Second)
		defer cancel()
		NewWorker(queue, &fakeProvider{}, fakeGate{}, fakeGate{}, Options{MessagesPerSecond: 100}, slog.New(slog.DiscardHandler)).Run(ctx)
		if queue.counts != 3 || queue.outcomeCounts != 3 {
			t.Errorf("counted %d and %d times, want at the start and after every interval", queue.counts, queue.outcomeCounts)
		}
	})
}
