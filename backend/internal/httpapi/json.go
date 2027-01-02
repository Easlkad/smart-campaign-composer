package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

// maxBodyBytes has room for two texts in three languages with the longest emails.
const maxBodyBytes = 128 << 10

// A client that sends or reads slower than this may not hold a connection. The
// server itself has no such limits, because an answer may stream for hours.
const (
	bodyTimeout  = 10 * time.Second
	eventTimeout = 10 * time.Second
)

// limitBodyTime gives the body of a request a deadline. It stays when a handler
// fails or does not read the body: the server waits for the rest of it before
// it sends the answer.
func limitBodyTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 {
			// Not every writer has deadlines, those of tests do not.
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(bodyTimeout))
		}
		next.ServeHTTP(w, r)
	})
}

// readJSON wants exactly one value, and so reads the body to its end.
func readJSON(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("the body must end after one JSON value")
	}
	// From here on a deadline would end a long answer, as if the client had left.
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status line is already sent, so a failed write cannot be reported to the client.
	_ = json.NewEncoder(w).Encode(body)
}
