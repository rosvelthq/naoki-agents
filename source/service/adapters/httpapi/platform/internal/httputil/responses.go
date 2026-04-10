package httputil

import (
	"encoding/json"
	"log"
	"net/http"
)

// MaxRequestBody caps JSON request body reads to prevent OOM from
// oversized payloads. 1 MiB is generous for auth endpoints.
const MaxRequestBody = 1 << 20 // 1 MiB

// ErrorResponse is the standard JSON error envelope.
type ErrorResponse struct {
	Error string `json:"error"`
}

// WriteJSON serialises v as JSON and writes it with the given status code.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// Header already sent; log and move on.
		log.Printf("httputil: WriteJSON encode: %v", err)
	}
}

// WriteError sends a standard error response.
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, ErrorResponse{Error: message})
}

// DecodeBody reads a size-limited JSON body into dst.
func DecodeBody(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, MaxRequestBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
