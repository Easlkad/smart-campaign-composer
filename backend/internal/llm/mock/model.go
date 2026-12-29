// Package mock imitates the LLM with simple keyword rules, so that the
// application and its tests run without an API key.
package mock

import "time"

// Model understands only a few Turkish and English phrases. Its answers go through the
// same verification as the answers of the real model.
type Model struct {
	// PieceDelay is the pause before each piece of a streamed answer.
	PieceDelay time.Duration
}
