package redisstate

import (
	"context"
	"errors"
	"sync"
	"time"
)

// longestLoad ends a load that nobody may be waiting for any more.
const longestLoad = 30 * time.Second

var errLoadBroken = errors.New("loading ended without an answer")

// sharedLoads lets callers who need the same thing at the same time wait for
// one answer. Without it, every editor would ask the database the same slow
// question when the cache is empty.
type sharedLoads struct {
	mutex   sync.Mutex
	running map[string]*sharedLoad
}

// sharedLoad has its answer as soon as done is closed.
type sharedLoad struct {
	done  chan struct{}
	value any
	err   error
}

// do runs load, or waits for the one that is running for the same key.
func (s *sharedLoads) do(ctx context.Context, key string, load func(context.Context) (any, error)) (any, error) {
	current, isFirst := s.join(key)
	if isFirst {
		defer s.finish(key, current)
		// Others may be waiting, so the load goes on when the first caller leaves.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), longestLoad)
		defer cancel()
		current.value, current.err = load(ctx)
		return current.value, current.err
	}
	select {
	case <-current.done:
		return current.value, current.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *sharedLoads) join(key string) (current *sharedLoad, isFirst bool) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if current, found := s.running[key]; found {
		return current, false
	}
	if s.running == nil {
		s.running = map[string]*sharedLoad{}
	}
	// The error stays when the load panics, so that nobody takes the empty value.
	current = &sharedLoad{done: make(chan struct{}), err: errLoadBroken}
	s.running[key] = current
	return current, true
}

func (s *sharedLoads) finish(key string, current *sharedLoad) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	delete(s.running, key)
	close(current.done)
}
