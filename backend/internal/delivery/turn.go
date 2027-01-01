package delivery

import (
	"context"
	"time"
)

const (
	// TurnTolerance is how late a message may leave. At 95 messages per second
	// it adds at most three to any second, which stays below the 100 that the
	// provider allows and leaves room for delays on the network.
	TurnTolerance = 30 * time.Millisecond
	// maxCheckAge is how old the last look at the consent may be when a message
	// leaves. It also keeps every message far inside its lease.
	maxCheckAge = 2 * time.Second
)

// turn is the short time in which a message may leave.
type turn struct{ from, until time.Time }

// bookedTurn takes the moments before and after the question to the limiter.
// The answer was given somewhere between them, so the turn begins as late and
// ends as early as it can be.
func bookedTurn(asked, answered time.Time, wait time.Duration) turn {
	return turn{from: answered.Add(wait), until: asked.Add(wait + TurnTolerance)}
}

func (t turn) after(pause time.Duration) turn {
	return turn{from: t.from.Add(pause), until: t.until.Add(pause)}
}

// waitForTurn returns true at a moment in which the message may leave. When the
// worker or the database was too slow, the turn is over and somebody else may
// be sending now, so the message needs another one. It returns false when the
// check of the customer would be too old by then.
func (w *Worker) waitForTurn(ctx context.Context, channel Channel, own turn, checkedAt time.Time) bool {
	deadline := checkedAt.Add(maxCheckAge)
	for !own.from.After(deadline) {
		sleep(ctx, time.Until(own.from))
		now := time.Now()
		if now.After(deadline) {
			return false
		}
		if !now.After(own.until) {
			return true
		}
		var err error
		if own, err = w.bookAgain(ctx, channel, deadline); err != nil {
			w.logger.ErrorContext(ctx, "cannot book another turn", "channel", channel, "error", err)
			return false
		}
	}
	return false
}

// bookAgain asks until there is a place. A turn after the deadline is of no use.
func (w *Worker) bookAgain(ctx context.Context, channel Channel, deadline time.Time) (turn, error) {
	for {
		asked := time.Now()
		booking, err := w.limiter.ReserveAgain(ctx, channel)
		if err != nil {
			return turn{}, err
		}
		own := bookedTurn(asked, time.Now(), booking.Wait)
		if booking.Booked || own.from.After(deadline) {
			return own, nil
		}
		sleep(ctx, booking.Wait)
	}
}
