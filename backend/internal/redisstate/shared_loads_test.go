package redisstate

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"smart-campaign-composer/internal/segment"
)

func TestCallersShareOneLoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var loads sharedLoads
		var calls atomic.Int32
		slowly := func(context.Context) (any, error) {
			time.Sleep(time.Second)
			return calls.Add(1), nil
		}
		ask := func(key string, want int32) {
			if got, err := loads.do(t.Context(), key, slowly); err != nil || got != want {
				t.Errorf("got %v, error %v, want %d", got, err, want)
			}
		}
		var callers sync.WaitGroup
		for range 50 {
			callers.Go(func() { ask("a", 1) })
		}
		callers.Wait()
		ask("a", 2) // Nothing is remembered.
		ask("b", 3)
		if len(loads.running) > 0 {
			t.Errorf("%d loads were not forgotten", len(loads.running))
		}
	})
}

func TestALoadSurvivesItsFirstCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var loads sharedLoads
		slowly := func(ctx context.Context) (any, error) {
			select {
			case <-time.After(time.Second):
				return "answer", nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		first, leave := context.WithCancel(t.Context())
		go loads.do(first, "a", slowly)
		synctest.Wait()
		impatient, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		go func() {
			if _, err := loads.do(impatient, "a", slowly); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("a caller who left got error %v", err)
			}
		}()
		leave()
		startedAt := time.Now()
		if got, err := loads.do(t.Context(), "a", slowly); got != "answer" || err != nil || time.Since(startedAt) != time.Second {
			t.Errorf("got %v, error %v after %s", got, err, time.Since(startedAt))
		}
	})
}

func TestABrokenLoadIsNoAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var loads sharedLoads
		go func() {
			defer func() { _ = recover() }()
			loads.do(t.Context(), "a", func(context.Context) (any, error) {
				time.Sleep(time.Second)
				panic("broken")
			})
		}()
		synctest.Wait()
		if _, err := loads.do(t.Context(), "a", nil); !errors.Is(err, errLoadBroken) {
			t.Errorf("got error %v, want %v", err, errLoadBroken)
		}
	})
}

// slowCustomers answers with the number of the question.
type slowCustomers struct {
	fakeCustomers
	asked   atomic.Int32
	started chan struct{}
}

func (c *slowCustomers) Vocabulary(context.Context) (segment.Vocabulary, error) {
	number := c.asked.Add(1)
	c.started <- struct{}{}
	time.Sleep(300 * time.Millisecond)
	return segment.Vocabulary{Cities: []string{[]string{"", "before", "after"}[number]}}, nil
}

// Whoever asks after a deletion must not get what was read before it.
func TestNobodyJoinsALoadFromBeforeAChange(t *testing.T) {
	client := newTestClient(t)
	source := &slowCustomers{started: make(chan struct{}, 2)}
	facts := NewContentFacts(client, source, slog.New(slog.DiscardHandler))
	expect := func(want string) {
		if got, err := facts.Vocabulary(t.Context()); err != nil || got.Cities[0] != want {
			t.Errorf("got %v, error %v, want %s", got.Cities, err, want)
		}
	}
	var editors sync.WaitGroup
	editors.Go(func() { expect("before") })
	<-source.started
	if err := ForgetCustomers(t.Context(), client); err != nil {
		t.Fatal(err)
	}
	for range 50 {
		editors.Go(func() { expect("after") })
	}
	editors.Wait()
	if asked := source.asked.Load(); asked != 2 {
		t.Errorf("asked the database %d times, want twice", asked)
	}
}
