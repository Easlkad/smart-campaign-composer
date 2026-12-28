// Package mockprovider imitates the company that delivers SMS and email. It
// is slow and unreliable on purpose, and it delivers nothing.
package mockprovider

import (
	"math/rand/v2"
	"sync"
	"time"
)

// ratePerSecond is the limit of each channel, counted over any full second.
const ratePerSecond = 100

// Options decide how the provider behaves.
type Options struct {
	// Idempotent providers deliver a message with a known key only once.
	Idempotent bool
	// Failures switches the random failures on.
	Failures bool
	// The time that the provider needs for an answer.
	MinLatency, MaxLatency time.Duration
}

// answer says what happened to a message. The zero value is not an answer.
type answer string

const (
	accepted answer = "accepted"
	// rejected is final: the same message would be rejected again.
	rejected answer = "rejected"
	// The message was not processed and may be sent again.
	overLimit answer = "over_limit"
	throttled answer = "throttled"
	failed    answer = "failed"
	// answerLost means accepted, but the sender never hears about it.
	answerLost answer = "answer_lost"
)

// chances holds the share of requests that end in each random outcome.
var chances = []struct {
	outcome answer
	share   float64
}{
	{throttled, 0.02},
	{failed, 0.05},
	{rejected, 0.01},
	{answerLost, 0.01},
}

// Stats shows what the provider has seen since it started.
type Stats struct {
	// Delivered counts messages, including those that went out twice.
	Delivered int `json:"delivered"`
	// DeliveredTwice counts deliveries of a key that was already delivered.
	DeliveredTwice int `json:"delivered_twice"`
	// Repeated counts requests that were answered from memory.
	Repeated int `json:"repeated"`
	// OverLimit counts requests beyond the rate limit, Throttled random ones.
	OverLimit int `json:"over_limit"`
	Throttled int `json:"throttled"`
	Failed    int `json:"failed"`
	Rejected  int `json:"rejected"`
}

// provider remembers everything in memory, so a restart forgets the keys.
type provider struct {
	options Options

	mutex     sync.Mutex
	requests  map[string][]time.Time // The last second of each channel.
	answers   map[string]answer
	delivered map[string]bool
	stats     Stats
}

func newProvider(options Options) *provider {
	return &provider{
		options:   options,
		requests:  map[string][]time.Time{},
		answers:   map[string]answer{},
		delivered: map[string]bool{},
	}
}

// withinLimit counts the request unless its channel is full.
func (p *provider) withinLimit(channel string) bool {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	now := time.Now()
	recent := p.requests[channel]
	for len(recent) > 0 && now.Sub(recent[0]) >= time.Second {
		recent = recent[1:]
	}
	if len(recent) >= ratePerSecond {
		p.requests[channel] = recent
		p.stats.OverLimit++
		return false
	}
	p.requests[channel] = append(recent, now)
	return true
}

// process decides about a message. The luck is a number from 0 to 1. The
// lock covers the whole decision, so two requests with the same key cannot
// both be new.
func (p *provider) process(key string, luck float64) answer {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	if known, ok := p.answers[key]; ok && p.options.Idempotent {
		p.stats.Repeated++
		return known
	}

	outcome := accepted
	if p.options.Failures {
		outcome = pickOutcome(luck)
	}
	switch outcome {
	case accepted, answerLost:
		p.deliver(key)
		p.answers[key] = accepted
	case rejected:
		p.stats.Rejected++
		p.answers[key] = rejected
	case throttled:
		p.stats.Throttled++
	case failed:
		p.stats.Failed++
	}
	return outcome
}

func (p *provider) deliver(key string) {
	p.stats.Delivered++
	if p.delivered[key] {
		p.stats.DeliveredTwice++
	}
	p.delivered[key] = true
}

func (p *provider) readStats() Stats {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	return p.stats
}

func (p *provider) latency() time.Duration {
	spread := p.options.MaxLatency - p.options.MinLatency
	return p.options.MinLatency + time.Duration(rand.Float64()*float64(spread))
}

func pickOutcome(luck float64) answer {
	for _, chance := range chances {
		if luck < chance.share {
			return chance.outcome
		}
		luck -= chance.share
	}
	return accepted
}
