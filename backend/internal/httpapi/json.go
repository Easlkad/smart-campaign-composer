package httpapi

import (
	"encoding/json"
	"net/http"
)

const maxBodyBytes = 64 << 10

// apiError is the body of every failed request. The code is for the web
// application, the message is for people.
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status line is already sent, so a failed write cannot be reported to the client.
	_ = json.NewEncoder(w).Encode(body)
}
