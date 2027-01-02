package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// eventStream writes server-sent events. It sends the headers with the first
// event, so a request that fails earlier can still get a normal error status.
type eventStream struct {
	writer  http.ResponseWriter
	started bool
}

func (s *eventStream) send(event string, data any) error {
	// Encoded JSON has no line breaks, which would end the event too early.
	encoded, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}

	if !s.started {
		s.writer.Header().Set("Content-Type", "text/event-stream")
		s.writer.Header().Set("Cache-Control", "no-cache")
		// Nginx would otherwise collect the events and deliver them together.
		s.writer.Header().Set("X-Accel-Buffering", "no")
		s.started = true
	}
	connection := http.NewResponseController(s.writer)
	_ = connection.SetWriteDeadline(time.Now().Add(eventTimeout))
	// The next request on this connection must not inherit it.
	defer func() { _ = connection.SetWriteDeadline(time.Time{}) }()
	if _, err := fmt.Fprintf(s.writer, "event: %s\ndata: %s\n\n", event, encoded); err != nil {
		return fmt.Errorf("send event: %w", err)
	}
	return connection.Flush()
}
