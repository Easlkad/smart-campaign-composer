// Package redisstate keeps the little state that all workers share. Losing
// it is harmless: the messages themselves live in Postgres.
package redisstate

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"smart-campaign-composer/internal/delivery"
)

//go:embed reserve.lua
var reserveSource string

var reserveScript = redis.NewScript(reserveSource)

// Limiter implements delivery.Limiter. It hands out places on a timeline
// instead of counting messages per second, so no second starts with a burst.
type Limiter struct {
	client   *redis.Client
	interval time.Duration
}

func NewLimiter(client *redis.Client, messagesPerSecond int) *Limiter {
	return &Limiter{client: client, interval: time.Second / time.Duration(messagesPerSecond)}
}

func (l *Limiter) Reserve(ctx context.Context, channel delivery.Channel, places int) (time.Duration, error) {
	needed := time.Duration(places) * l.interval
	wait, err := reserveScript.Run(ctx, l.client,
		[]string{"rate:" + string(channel)}, needed.Microseconds()).Int64()
	if err != nil {
		return 0, fmt.Errorf("reserve places: %w", err)
	}
	return time.Duration(wait) * time.Microsecond, nil
}
