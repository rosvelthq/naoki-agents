package log

import (
	"encoding/json"
	"maps"
)

// Entry is a read-only snapshot suitable for sinks.
type Entry struct {
	level    Level
	severity Severity
	message  string
	context  map[string]map[string]any
	tags     []string
}

var _ json.Marshaler = (*Entry)(nil)

// Snapshot constructs a read-only Entry from a Writable.
func Snapshot(wl Writable) Entry {
	u := Unwrap(wl)
	return Entry{
		level:    GetLevel(wl),
		severity: u.Severity,
		message:  u.Message,
		context:  cloneContext(u.Context),
		tags:     append([]string(nil), u.Tags...),
	}
}

func (e *Entry) Level() Level                       { return e.level }
func (e *Entry) Severity() Severity                 { return e.severity }
func (e *Entry) Message() string                    { return e.message }
func (e *Entry) Tags() []string                     { c := make([]string, len(e.tags)); copy(c, e.tags); return c }
func (e *Entry) Context() map[string]map[string]any { return cloneContext(e.context) }

func (e Entry) MarshalJSON() ([]byte, error) {
	type jsonEntry struct {
		Level    Level                     `json:"level"`
		Severity Severity                  `json:"severity,omitempty"`
		Message  string                    `json:"message"`
		Tags     []string                  `json:"tags,omitempty"`
		Context  map[string]map[string]any `json:"context,omitempty"`
	}
	return json.Marshal(jsonEntry{
		Level:    e.level,
		Severity: e.severity,
		Message:  e.message,
		Tags:     e.tags,
		Context:  e.context,
	})
}

func cloneContext(src map[string]map[string]any) map[string]map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]map[string]any, len(src))
	for k, inner := range src {
		if inner == nil {
			dst[k] = nil
			continue
		}
		innerCopy := make(map[string]any, len(inner))
		maps.Copy(innerCopy, inner)
		dst[k] = innerCopy
	}
	return dst
}
