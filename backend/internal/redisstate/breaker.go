package redisstate

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"smart-campaign-composer/internal/delivery"
)

//go:embed breaker_allow.lua
var allowSource string

//go:embed breaker_report.lua
var reportSource string

//go:embed breaker_return_probe.lua
var returnProbeSource string

var (
	allowScript       = redis.NewScript(allowSource)
	reportScript      = redis.NewScript(reportSource)
	returnProbeScript = redis.NewScript(returnProbeSource)
)

// BreakerSettings say when a channel stops and for how long.
type BreakerSettings struct {
	// Failures in a row that stop the channel.
	Failures int
	// The pause doubles each time a probe fails.
	FirstPause, LongestPause time.Duration
	// ProbeTimeout allows another probe when a worker has died with the first.
	ProbeTimeout time.Duration
}

var DefaultBreakerSettings = BreakerSettings{
	Failures: 10, FirstPause: 2 * time.Second, LongestPause: time.Minute, ProbeTimeout: 10 * time.Second,
}

// Breaker implements delivery.Breaker.
type Breaker struct {
	client   *redis.Client
	settings BreakerSettings
}

func NewBreaker(client *redis.Client, settings BreakerSettings) *Breaker {
	return &Breaker{client: client, settings: settings}
}

func (b *Breaker) Allow(ctx context.Context, channel delivery.Channel) (delivery.Permit, error) {
	answer, err := allowScript.Run(ctx, b.client,
		[]string{breakerKey(channel)}, b.settings.ProbeTimeout.Milliseconds()).Int64Slice()
	if err != nil {
		return delivery.Permit{}, fmt.Errorf("ask the breaker: %w", err)
	}
	return delivery.Permit{Wait: time.Duration(answer[0]) * time.Millisecond, Probe: answer[1] == 1}, nil
}

func (b *Breaker) Report(ctx context.Context, channel delivery.Channel, healthy bool, retryAfter time.Duration) (time.Duration, error) {
	pause, err := reportScript.Run(ctx, b.client, []string{breakerKey(channel)},
		healthy, retryAfter.Milliseconds(), b.settings.Failures,
		b.settings.FirstPause.Milliseconds(), b.settings.LongestPause.Milliseconds()).Int64()
	if err != nil {
		return 0, fmt.Errorf("report to the breaker: %w", err)
	}
	return time.Duration(pause) * time.Millisecond, nil
}

// ReturnProbe lets the next worker probe at once. Only an existing breaker is
// changed: a report may have closed it in the meantime.
func (b *Breaker) ReturnProbe(ctx context.Context, channel delivery.Channel) error {
	if err := returnProbeScript.Run(ctx, b.client, []string{breakerKey(channel)}).Err(); err != nil {
		return fmt.Errorf("return the probe: %w", err)
	}
	return nil
}

func breakerKey(channel delivery.Channel) string { return "breaker:" + string(channel) }
