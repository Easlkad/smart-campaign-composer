package metrics

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/delivery"
)

// providerBuckets end at the timeout of a request, which is 5 seconds.
var providerBuckets = []float64{0.025, 0.05, 0.1, 0.2, 0.5, 1, 2.5, 5}

// resultRetry replaces the status "pending", which would be unclear here.
const resultRetry = "retry"

// knownResults are counted from zero. Prometheus sees only a change, so a
// counter that appears with its first messages would lose them.
var knownResults = map[string][]string{
	string(delivery.Sent): {""},
	string(delivery.Failed): {
		delivery.ReasonRejected, delivery.ReasonTooManyAttempts, delivery.ReasonRetriedTooLong, delivery.ReasonUnfitContent, delivery.ReasonUntrustedLink,
	},
	string(delivery.Unknown): {delivery.ReasonNoAnswer},
	string(delivery.Skipped): {delivery.ReasonNoConsent, delivery.ReasonLeftSegment, delivery.ReasonCustomerDeleted},
	resultRetry: {
		delivery.ReasonThrottled, delivery.ReasonUnavailable, delivery.ReasonUnauthorized, delivery.ReasonNoAnswer,
		delivery.ReasonDelayed,
	},
}

// Queue counts what happens to the messages.
type Queue struct {
	delivery.Queue
	results   *prometheus.CounterVec
	prepared  *prometheus.CounterVec
	recovered *prometheus.CounterVec
	cancelled *prometheus.CounterVec
}

func NewQueue(registry prometheus.Registerer, queue delivery.Queue) *Queue {
	results := newCounter(registry, "message_results_total",
		"Results of messages. A message that is tried again has several.", "channel", "result", "reason")
	for _, channel := range delivery.Channels {
		for result, reasons := range knownResults {
			for _, reason := range reasons {
				results.WithLabelValues(string(channel), result, reason)
			}
		}
	}
	return &Queue{
		Queue:   queue,
		results: results,
		prepared: newCounter(registry, "messages_prepared_total",
			"Messages that were written for the recipients of approved campaigns."),
		recovered: newCounter(registry, "messages_recovered_total",
			"Messages whose worker has disappeared."),
		cancelled: newCounter(registry, "messages_cancelled_total",
			"Waiting messages that were closed because their campaign was stopped."),
	}
}

func (q *Queue) Prepare(ctx context.Context) (delivery.Prepared, error) {
	prepared, err := q.Queue.Prepare(ctx)
	q.prepared.WithLabelValues().Add(float64(prepared.Messages))
	q.cancelled.WithLabelValues().Add(float64(prepared.Cancelled))
	return prepared, err
}

func (q *Queue) Claim(ctx context.Context, channel delivery.Channel, limit int) (delivery.Batch, error) {
	batch, err := q.Queue.Claim(ctx, channel, limit)
	for _, reason := range batch.Skipped {
		q.results.WithLabelValues(string(channel), string(delivery.Skipped), reason).Inc()
	}
	return batch, err
}

func (q *Queue) Finish(ctx context.Context, message delivery.Message, result delivery.Result) error {
	if err := q.Queue.Finish(ctx, message, result); err != nil {
		return err
	}
	name := string(result.Status)
	if result.Status == delivery.Pending {
		name = resultRetry
	}
	q.results.WithLabelValues(string(message.Channel), name, result.Reason).Inc()
	return nil
}

func (q *Queue) Recover(ctx context.Context, sendAgain bool) (int, error) {
	count, err := q.Queue.Recover(ctx, sendAgain)
	q.recovered.WithLabelValues().Add(float64(count))
	return count, err
}

func (q *Queue) CancelStopped(ctx context.Context) (int, error) {
	count, err := q.Queue.CancelStopped(ctx)
	q.cancelled.WithLabelValues().Add(float64(count))
	return count, err
}

// Provider measures the requests to the provider.
type Provider struct {
	provider delivery.Provider
	duration *prometheus.HistogramVec
}

func NewProvider(registry prometheus.Registerer, provider delivery.Provider) *Provider {
	duration := newHistogram(registry, "provider_request_duration_seconds",
		"Time until the provider has answered.", providerBuckets, "channel", "outcome")
	for _, channel := range delivery.Channels {
		for kind := delivery.NoAnswer; kind <= delivery.Unauthorized; kind++ {
			duration.WithLabelValues(string(channel), kind.String())
		}
	}
	return &Provider{provider: provider, duration: duration}
}

func (p *Provider) Send(ctx context.Context, letter delivery.Letter) delivery.Outcome {
	startedAt := time.Now()
	outcome := p.provider.Send(ctx, letter)
	p.duration.WithLabelValues(string(letter.Channel), outcome.Kind.String()).Observe(time.Since(startedAt).Seconds())
	return outcome
}

// Limiter counts the messages that came too late for their turn.
type Limiter struct {
	delivery.Limiter
	missed *prometheus.CounterVec
}

func NewLimiter(registry prometheus.Registerer, limiter delivery.Limiter) *Limiter {
	missed := newCounter(registry, "turns_missed_total",
		"Messages that had to wait for another turn, because this worker was too slow.", "channel")
	for _, channel := range delivery.Channels {
		missed.WithLabelValues(string(channel))
	}
	return &Limiter{Limiter: limiter, missed: missed}
}

func (l *Limiter) ReserveAgain(ctx context.Context, channel delivery.Channel) (delivery.Booking, error) {
	booking, err := l.Limiter.ReserveAgain(ctx, channel)
	// A message may have to ask several times, but it has missed one turn.
	if booking.Booked || err != nil {
		l.missed.WithLabelValues(string(channel)).Inc()
	}
	return booking, err
}

// Breaker counts how often a channel was stopped.
type Breaker struct {
	delivery.Breaker
	stops *prometheus.CounterVec
}

func NewBreaker(registry prometheus.Registerer, breaker delivery.Breaker) *Breaker {
	stops := newCounter(registry, "channel_stops_total",
		"How often this worker has stopped a channel, because the provider kept failing.", "channel")
	for _, channel := range delivery.Channels {
		// The first stop needs a zero before it as well.
		stops.WithLabelValues(string(channel))
	}
	return &Breaker{Breaker: breaker, stops: stops}
}

func (b *Breaker) Report(ctx context.Context, channel delivery.Channel, healthy bool, retryAfter time.Duration) (time.Duration, error) {
	pause, err := b.Breaker.Report(ctx, channel, healthy, retryAfter)
	if pause > 0 {
		b.stops.WithLabelValues(string(channel)).Inc()
	}
	return pause, err
}
