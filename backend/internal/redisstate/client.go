package redisstate

import (
	"time"

	"github.com/redis/go-redis/v9"
)

// timeout is short, because Redis is close and its users can do without it
// for a while.
const timeout = time.Second

func NewClient(addr string) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr: addr, DialTimeout: timeout, ReadTimeout: timeout, WriteTimeout: timeout,
		// The callers have their own way to go on, so they should not wait
		// for five attempts, which is the default.
		DialerRetries: 1, MaxRetries: 1,
	})
}
