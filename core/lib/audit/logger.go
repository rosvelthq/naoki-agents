package audit

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Logger writes structured JSON audit events (one object per line) for director output,
// validation, and execution. Safe for concurrent use.
type Logger struct {
	w   io.Writer
	mu  sync.Mutex
	on  bool
}

// Event types for audit.
const (
	EventDirectorResponse = "director_response"
	EventValidationReject = "validation_reject"
	EventValidationAccept = "validation_accept"
	EventExecution       = "execution"
)

// NewLogger returns a logger that writes to w when enabled. If w is nil or enabled is false, Log is a no-op.
func NewLogger(w io.Writer, enabled bool) *Logger {
	return &Logger{w: w, on: enabled}
}

// Log writes a single JSON object line: {"event": eventType, "ts": RFC3339, ...fields}.
// Sensitive fields (e.g. full response body) can be omitted or redacted by the caller.
func (l *Logger) Log(eventType string, fields map[string]interface{}) {
	if !l.on || l.w == nil {
		return
	}
	obj := make(map[string]interface{}, len(fields)+2)
	obj["event"] = eventType
	obj["ts"] = time.Now().UTC().Format(time.RFC3339)
	for k, v := range fields {
		obj[k] = v
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	b, _ := json.Marshal(obj)
	fmt.Fprintln(l.w, string(b))
}

// FromEnv creates a Logger enabled when CODARA_AUDIT_LOG is set to "1" or "stderr" (write to stderr)
// or to a file path (write to that file). Returns disabled logger when unset or empty.
func FromEnv() *Logger {
	v := os.Getenv("CODARA_AUDIT_LOG")
	if v == "" {
		return &Logger{}
	}
	var w io.Writer = os.Stderr
	if v != "1" && v != "stderr" {
		f, err := os.OpenFile(v, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return &Logger{w: os.Stderr, on: true}
		}
		w = f
	}
	return &Logger{w: w, on: true}
}
