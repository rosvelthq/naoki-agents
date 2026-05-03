package retry

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ClassifyHTTPStatus maps an HTTP status code to an ErrorClass.
func ClassifyHTTPStatus(status int) ErrorClass {
	switch {
	case status == http.StatusRequestTimeout: // 408
		return ClassTimeout
	case status == http.StatusConflict: // 409
		return ClassTransient
	case status == http.StatusTooManyRequests: // 429
		return ClassRateLimit
	case status >= 500:
		return ClassServerError
	case status == http.StatusBadRequest: // 400
		return ClassBadRequest
	case status == http.StatusUnauthorized || status == http.StatusForbidden: // 401, 403
		return ClassUnauthorized
	case status == http.StatusNotFound: // 404
		return ClassNotFound
	default:
		return ClassPermanent
	}
}

// ClassifyConnError classifies network/connection errors by inspecting the
// error message. Returns ClassTransient for known transient patterns,
// ClassPermanent otherwise.
func ClassifyConnError(err error) ErrorClass {
	if err == nil {
		return ClassPermanent
	}
	msg := strings.ToLower(err.Error())
	transient := []string{
		"connection reset", "connection refused",
		"broken pipe", "eof", "timeout",
		"temporary failure", "no such host",
	}
	for _, hint := range transient {
		if strings.Contains(msg, hint) {
			return ClassTransient
		}
	}
	return ClassPermanent
}

// ParseRetryAfter parses a Retry-After header value into a Duration.
// Supports both seconds (integer) and HTTP-date formats.
// Returns 0 if the header is empty or unparseable.
func ParseRetryAfter(header string) time.Duration {
	if header == "" {
		return 0
	}
	// Try seconds first.
	if secs, err := strconv.Atoi(header); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	// Try HTTP-date.
	if t, err := http.ParseTime(header); err == nil {
		d := time.Until(t)
		if d > 0 {
			return d
		}
	}
	return 0
}

// IsPromptTooLong checks whether an error message indicates the prompt
// exceeds the model's context window.
func IsPromptTooLong(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "prompt is too long") ||
		strings.Contains(lower, "context length exceeded") ||
		strings.Contains(lower, "maximum context length")
}
