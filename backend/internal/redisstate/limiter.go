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

const (
	// pauseAfterLoss begins when Redis has lost its data. It must last until the
	// places that were handed out before are over, and the provider has forgotten
	// the messages that were sent in them.
	pauseAfterLoss = 2 * time.Second
	providerMemory = time.Second
	// networkDelay is how much later than it was sent a message may arrive. The
	// longest in the trials were 81ms, on new connections.
	networkDelay = 100 * time.Millisecond
	// longestBooking is what remains of the pause for places handed out. So the
	// pause is long enough for any number of workers.
	longestBooking = pauseAfterLoss - providerMemory - delivery.TurnTolerance - networkDelay
)

// Limiter implements delivery.Limiter. It hands out places on a timeline
// instead of counting messages per second, so no second starts with a burst.
type Limiter struct {
	client   *redis.Client
	interval time.Duration
}

func NewLimiter(client *redis.Client, messagesPerSecond int) *Limiter {
	return &Limiter{client: client, interval: time.Second / time.Duration(messagesPerSecond)}
}

func (l *Limiter) Reserve(ctx context.Context, channel delivery.Channel, places int) (delivery.Booking, error) {
	needed := time.Duration(places) * l.interval
	answer, err := reserveScript.Run(ctx, l.client,
		[]string{"rate:" + string(channel)}, needed.Microseconds(), pauseAfterLoss.Microseconds(), longestBooking.Microseconds()).Int64Slice()
	if err != nil {
		return delivery.Booking{}, fmt.Errorf("reserve places: %w", err)
	}
	return delivery.Booking{Booked: answer[0] == 1, Wait: time.Duration(answer[1]) * time.Microsecond}, nil
}

func (l *Limiter) ReserveAgain(ctx context.Context, channel delivery.Channel) (delivery.Booking, error) {
	return l.Reserve(ctx, channel, 1)
}
