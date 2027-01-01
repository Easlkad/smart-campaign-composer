package compose

import "slices"

// DeclineReason says why the model writes no text for a brief. It is a fixed
// list instead of a sentence, so it means the same in every language and
// nothing that the model wrote can be taken for a message to customers.
type DeclineReason string

const notDeclined DeclineReason = "no"

// DeclineReasons are the answers that the model may give.
var DeclineReasons = []DeclineReason{notDeclined, "fraud", "deception", "illegal", "hate_or_threat", "personal_data", "other"}

// DeclinedError is an ErrRefused with a reason.
type DeclinedError struct{ Reason DeclineReason }

func (e *DeclinedError) Error() string { return ErrRefused.Error() + ": " + string(e.Reason) }
func (e *DeclinedError) Unwrap() error { return ErrRefused }

// isText reports whether the model has written a text. The field may be
// missing, because only real models need it.
func (r DeclineReason) isText() bool { return r == "" || r == notDeclined }

func (r DeclineReason) isKnown() bool { return r == "" || slices.Contains(DeclineReasons, r) }
