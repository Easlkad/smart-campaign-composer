package delivery

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"smart-campaign-composer/internal/content"
)

// Queue holds the messages of approved campaigns.
type Queue interface {
	// Prepare writes the messages for some recipients of an approved campaign.
	// No messages mean that nobody is left for now. A *PartError means that the
	// next recipients can be tried right away.
	Prepare(ctx context.Context) (Prepared, error)
	// HasDue says whether there is anything to claim.
	HasDue(ctx context.Context, channel Channel) (bool, error)
	// Claim takes messages that are due. It skips and closes those whose
	// customer has withdrawn the consent or left the segment.
	Claim(ctx context.Context, channel Channel, limit int) (Batch, error)
	// Finish saves the result of a message that this worker has taken.
	Finish(ctx context.Context, message Message, result Result) error
	// Recover deals with messages whose worker has disappeared. They are sent
	// again only when that cannot deliver them twice.
	Recover(ctx context.Context, sendAgain bool) (int, error)
	// CancelStopped closes some waiting messages of stopped campaigns and
	// returns how many. Zero means that nothing is left to do for now.
	CancelStopped(ctx context.Context) (int, error)
	// CountFinished saves the numbers of finished campaigns and returns for how
	// many. It limits its own time.
	CountFinished(ctx context.Context) (int, error)
	// CountOutcomes counts for the reports, and returns for how many campaigns.
	// It limits its own time, and mostly has nothing to do yet.
	CountOutcomes(ctx context.Context) (int, error)
}

type Provider interface {
	Send(ctx context.Context, letter Letter) Outcome
}

// Booking is the answer of the limiter.
type Booking struct {
	// Booked is false when too many places are booked already.
	Booked bool
	// Wait is the time until the first place, or until the next question.
	Wait time.Duration
}

// Limiter shares the rate limit of a channel between all workers.
type Limiter interface {
	// Reserve books the next free places.
	Reserve(ctx context.Context, channel Channel, places int) (Booking, error)
	// ReserveAgain books one place for a message that has missed its own.
	ReserveAgain(ctx context.Context, channel Channel) (Booking, error)
}

// Permit says whether a channel may be used right now.
type Permit struct {
	// Wait is zero when sending is allowed.
	Wait time.Duration
	// Probe allows a single message, to test a channel that had failed.
	Probe bool
}

// Breaker stops a channel for all workers while the provider is in trouble.
type Breaker interface {
	Allow(ctx context.Context, channel Channel) (Permit, error)
	// Report returns the pause when this result has stopped the channel.
	Report(ctx context.Context, channel Channel, healthy bool, retryAfter time.Duration) (time.Duration, error)
	// ReturnProbe gives a probe back that did not reach the provider.
	ReturnProbe(ctx context.Context, channel Channel) error
}

const (
	batchSize = 10
	// maxInFlight allows for a slow provider: at full speed, requests that
	// take half a second need 50 places.
	maxInFlight     = 60
	idlePause       = 500 * time.Millisecond
	errorPause      = time.Second
	longestWait     = time.Second
	recoverInterval = 10 * time.Second
	cancelInterval  = time.Second
	// countInterval may be long: until then the list counts itself.
	countInterval = 10 * time.Second
	// prepareInterval is short, because the first message of a campaign waits
	// for it.
	prepareInterval = 250 * time.Millisecond
	// queueTimeout keeps a stuck database from holding up the worker, and its
	// shutdown, forever.
	queueTimeout = 5 * time.Second
	// SendTimeout is the longest that a request to the provider may take.
	SendTimeout = 5 * time.Second
	// Lease is how long a message belongs to the worker that has taken it. After
	// it, the worker counts as lost. So it must be longer than everything that a
	// worker does with a message.
	Lease = 30 * time.Second
)

type Options struct {
	// Idempotent and MessagesPerSecond describe the provider.
	Idempotent        bool
	MessagesPerSecond int
	// TrustedSites are the only ones that a message may link to.
	TrustedSites content.Sites
}

type Worker struct {
	queue    Queue
	provider Provider
	limiter  Limiter
	breaker  Breaker
	options  Options
	logger   *slog.Logger
}

func NewWorker(queue Queue, provider Provider, limiter Limiter, breaker Breaker, options Options, logger *slog.Logger) *Worker {
	return &Worker{queue: queue, provider: provider, limiter: limiter, breaker: breaker, options: options, logger: logger}
}

// Run works until ctx is cancelled and then finishes the messages that it
// has already taken.
func (w *Worker) Run(ctx context.Context) {
	var loops sync.WaitGroup
	for _, channel := range Channels {
		loops.Go(func() { w.serve(ctx, channel) })
	}
	loops.Go(func() { w.prepareRegularly(ctx) })
	loops.Go(func() { w.recoverRegularly(ctx) })
	loops.Go(func() { w.cancelRegularly(ctx) })
	loops.Go(func() { w.countRegularly(ctx) })
	loops.Wait()
}

func (w *Worker) serve(ctx context.Context, channel Channel) {
	var sending sync.WaitGroup
	places := make(chan struct{}, maxInFlight)
	for ctx.Err() == nil {
		pause, err := w.sendBatch(ctx, channel, places, &sending)
		if err != nil && ctx.Err() == nil {
			w.logger.ErrorContext(ctx, "cannot send messages", "channel", channel, "error", err)
			pause = errorPause
		}
		sleep(ctx, pause)
	}
	sending.Wait()
}

// sendBatch waits for its turn before it takes messages. This way the last
// check of the consent happens just before the message is sent.
func (w *Worker) sendBatch(ctx context.Context, channel Channel, places chan struct{}, sending *sync.WaitGroup) (time.Duration, error) {
	permit, err := w.breaker.Allow(ctx, channel)
	if err != nil {
		return 0, err
	}
	if permit.Wait > 0 {
		return min(permit.Wait, longestWait), nil
	}
	size := batchSize
	if permit.Probe {
		size = 1
	}

	if !take(ctx, places, size) {
		return 0, nil // The worker stops. Another one may probe after a while.
	}
	claimed, err := w.claimInTurn(ctx, channel, size)
	batch := claimed.batch
	release(places, size-len(batch.Messages))
	if permit.Probe && len(batch.Messages) == 0 {
		err = errors.Join(err, w.breaker.ReturnProbe(context.WithoutCancel(ctx), channel))
	}
	if err != nil {
		return 0, err
	}
	if claimed.askAgainIn > 0 {
		return min(claimed.askAgainIn, longestWait), nil
	}
	if batch.empty() {
		return 0, w.waitForWork(ctx, channel)
	}

	// Taken messages are sent even when the worker is asked to stop.
	sendCtx := context.WithoutCancel(ctx)
	for i, message := range batch.Messages {
		sending.Go(func() {
			defer release(places, 1)
			own := claimed.turn.after(time.Duration(i) * w.interval())
			w.deliver(sendCtx, message, own, claimed.checkedAt)
		})
	}
	return 0, nil
}

// waitForWork only looks at the queue. An idle worker that kept asking for its
// turn would book places that the busy ones need.
func (w *Worker) waitForWork(ctx context.Context, channel Channel) error {
	for ctx.Err() == nil {
		sleep(ctx, idlePause)
		due, err := w.hasDue(ctx, channel)
		if due || err != nil {
			return err
		}
	}
	return nil
}

func (w *Worker) hasDue(ctx context.Context, channel Channel) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	return w.queue.HasDue(ctx, channel)
}

// claimedBatch comes with the turn of its first message.
type claimedBatch struct {
	batch     Batch
	turn      turn
	checkedAt time.Time
	// askAgainIn is set when the limiter had no places.
	askAgainIn time.Duration
}

func (w *Worker) claimInTurn(ctx context.Context, channel Channel, size int) (claimedBatch, error) {
	asked := time.Now()
	booking, err := w.limiter.Reserve(ctx, channel, size)
	if err != nil {
		return claimedBatch{}, err
	}
	if !booking.Booked {
		return claimedBatch{askAgainIn: booking.Wait}, nil
	}
	claimed := claimedBatch{turn: bookedTurn(asked, time.Now(), booking.Wait)}
	sleep(ctx, booking.Wait)
	if ctx.Err() != nil {
		return claimedBatch{}, ctx.Err()
	}
	// Once started, taking messages must not be interrupted: they could be
	// taken in the database without this worker knowing it.
	claimCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), queueTimeout)
	defer cancel()
	claimed.checkedAt = time.Now()
	claimed.batch, err = w.queue.Claim(claimCtx, channel, size)
	return claimed, err
}

// interval is the distance between two messages at full speed.
func (w *Worker) interval() time.Duration {
	return time.Second / time.Duration(w.options.MessagesPerSecond)
}

func (w *Worker) deliver(ctx context.Context, message Message, own turn, checkedAt time.Time) {
	result := w.send(ctx, message, own, checkedAt)
	finishCtx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	if err := w.queue.Finish(finishCtx, message, result); err != nil {
		// The lease of the message will end, and Recover takes care of it.
		w.logger.ErrorContext(ctx, "cannot save the result", "message_id", message.ID, "status", result.Status, "error", err)
	}
}

func (w *Worker) send(ctx context.Context, message Message, own turn, checkedAt time.Time) Result {
	letter, err := message.personalize(w.options.TrustedSites)
	if err == nil && !w.waitForTurn(ctx, message.Channel, own, checkedAt) {
		err = errDelayed
	}
	if err == nil {
		// Only the time and the channel: the text is personal.
		w.logger.DebugContext(ctx, "message leaves", "channel", message.Channel)
		outcome := w.provider.Send(ctx, letter)
		w.report(ctx, message.Channel, outcome)
		return decide(message, outcome, w.options.Idempotent)
	}

	if err := w.breaker.ReturnProbe(ctx, message.Channel); err != nil {
		w.logger.ErrorContext(ctx, "cannot return the probe", "channel", message.Channel, "error", err)
	}
	if errors.Is(err, errDelayed) {
		// It goes back to the queue, where the customer is checked again.
		return Result{Status: Pending, Reason: ReasonDelayed}
	}
	if errors.Is(err, errUntrustedLink) {
		return Result{Status: Failed, Reason: ReasonUntrustedLink}
	}
	return Result{Status: Failed, Reason: ReasonUnfitContent}
}

func (w *Worker) report(ctx context.Context, channel Channel, outcome Outcome) {
	pause, err := w.breaker.Report(ctx, channel, outcome.healthy(), outcome.RetryAfter)
	if err != nil {
		w.logger.ErrorContext(ctx, "cannot report the provider's health", "channel", channel, "error", err)
	}
	if pause > 0 {
		w.logger.WarnContext(ctx, "channel stopped, the provider keeps failing", "channel", channel, "outcome", outcome.Kind.String(), "pause_ms", pause.Milliseconds())
	}
}

func (w *Worker) prepareRegularly(ctx context.Context) {
	for ctx.Err() == nil {
		prepared, err := w.prepare(ctx)
		broken, isBroken := errors.AsType[*PartError](err)
		switch {
		case isBroken:
			w.logBrokenPart(ctx, broken)
			// The short pause also limits the log when every part fails.
			sleep(ctx, prepareInterval)
		case err != nil && ctx.Err() == nil:
			w.logger.ErrorContext(ctx, "cannot prepare messages", "error", err)
			sleep(ctx, errorPause)
		case prepared.Messages == 0:
			sleep(ctx, prepareInterval)
		}
	}
}

func (w *Worker) logBrokenPart(ctx context.Context, broken *PartError) {
	level, text := slog.LevelWarn, "some recipients are tried again later"
	if broken.SetAside > 0 {
		level, text = slog.LevelError, "some recipients were set aside"
	}
	w.logger.Log(ctx, level, text, "campaign_id", broken.CampaignID, "part_id", broken.PartID,
		"failures", broken.Failures, "set_aside", broken.SetAside, "error", broken.Cause)
}

func (w *Worker) prepare(ctx context.Context) (Prepared, error) {
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	return w.queue.Prepare(ctx)
}

func (w *Worker) recoverRegularly(ctx context.Context) {
	for ctx.Err() == nil {
		recovered, err := w.recoverLost(ctx)
		if err != nil && ctx.Err() == nil {
			w.logger.ErrorContext(ctx, "cannot recover abandoned messages", "error", err)
		}
		if recovered > 0 {
			w.logger.WarnContext(ctx, "recovered abandoned messages", "count", recovered, "sent_again", w.options.Idempotent)
		}
		sleep(ctx, recoverInterval)
	}
}

func (w *Worker) recoverLost(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	return w.queue.Recover(ctx, w.options.Idempotent)
}

// cancelRegularly takes no turn at the limiter: nothing is sent.
func (w *Worker) cancelRegularly(ctx context.Context) {
	for ctx.Err() == nil {
		cancelled, err := w.cancelStopped(ctx)
		if err != nil && ctx.Err() == nil {
			w.logger.ErrorContext(ctx, "cannot cancel messages of stopped campaigns", "error", err)
		}
		if cancelled == 0 || err != nil {
			sleep(ctx, cancelInterval)
		}
	}
}

func (w *Worker) cancelStopped(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	return w.queue.CancelStopped(ctx)
}

func (w *Worker) countRegularly(ctx context.Context) {
	for ctx.Err() == nil {
		if _, err := w.queue.CountFinished(ctx); err != nil && ctx.Err() == nil {
			w.logger.ErrorContext(ctx, "cannot count finished campaigns", "error", err)
		}
		if _, err := w.queue.CountOutcomes(ctx); err != nil && ctx.Err() == nil {
			w.logger.ErrorContext(ctx, "cannot count for the reports", "error", err)
		}
		sleep(ctx, countInterval)
	}
}

// take reports false when ctx ended before every place was free.
func take(ctx context.Context, places chan struct{}, count int) bool {
	for taken := range count {
		select {
		case places <- struct{}{}:
		case <-ctx.Done():
			release(places, taken)
			return false
		}
	}
	return true
}

func release(places chan struct{}, count int) {
	for range count {
		<-places
	}
}

func sleep(ctx context.Context, pause time.Duration) {
	if pause <= 0 {
		return
	}
	select {
	case <-ctx.Done():
	case <-time.After(pause):
	}
}
