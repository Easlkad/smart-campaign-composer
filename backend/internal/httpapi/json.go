package httpapi

import (
	"encoding/json"
	"net/http"
)

// maxBodyBytes has room for two texts in three languages with the longest emails.
const maxBodyBytes = 128 << 10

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
