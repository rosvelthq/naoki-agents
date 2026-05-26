package execution

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// recordLogger captures every With modifier across the entire derived-logger tree.
// All instances share a single *[]func so With calls on any derived logger
// are visible from the root.
type recordLogger struct {
	shared *[]func(domainlog.Unknown) domainlog.Unknown
	local  []func(domainlog.Unknown) domainlog.Unknown
}

func newRecordLogger() *recordLogger {
	s := make([]func(domainlog.Unknown) domainlog.Unknown, 0)
	return &recordLogger{shared: &s}
}

func (r *recordLogger) With(mod func(domainlog.Unknown) domainlog.Unknown) output.Logger {
	*r.shared = append(*r.shared, mod)
	next := append(append([]func(domainlog.Unknown) domainlog.Unknown{}, r.local...), mod)
	return &recordLogger{shared: r.shared, local: next}
}

func (r *recordLogger) Log(domainlog.Writable) {}

// hasKey checks whether any accumulated With modifier (across the whole tree)
// sets the given key in the "fields" or "labels" namespace.
func hasKey(shared *[]func(domainlog.Unknown) domainlog.Unknown, key string) bool {
	u := domainlog.Unknown{}
	for _, mod := range *shared {
		u = mod(u)
	}
	for _, ns := range u.Context {
		if _, ok := ns[key]; ok {
			return true
		}
	}
	return false
}

// TestHandle_Kind locks the queue kind.
func TestHandle_Kind(t *testing.T) {
	h := New(nil, nil, nil, nil, nil)
	if h.Kind() != job.KindExecution {
		t.Errorf("Kind() = %q, want %q", h.Kind(), job.KindExecution)
	}
}

// TestHandle_BadPayloadIsTerminalFailed: malformed JSON must land Failed
// with a "payload:" prefix so retrying cannot loop.
func TestHandle_BadPayloadIsTerminalFailed(t *testing.T) {
	h := New(nil, nil, nil, nil, nil)
	res, err := h.Handle(context.Background(), job.Job{
		ID: "j-1", Kind: job.KindExecution, Payload: []byte("not-json"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Status != job.LogStatusFailed {
		t.Errorf("status = %q, want Failed", res.Status)
	}
	if !strings.HasPrefix(res.Note, "payload:") {
		t.Errorf("note = %q, want payload: prefix", res.Note)
	}
}

// TestHandle_TracingFields asserts that Handle seeds job_id and kind on the
// correlation logger before any use case is invoked.
func TestHandle_TracingFields(t *testing.T) {
	rl := newRecordLogger()
	h := New(nil, nil, nil, nil, nil).WithLogger(rl)

	// Bad payload triggers early return; no nil use-case panic.
	h.Handle(context.Background(), job.Job{ //nolint:errcheck
		ID: "j-exec-1", Kind: job.KindExecution, Payload: []byte("not-json"),
	})

	for _, key := range []string{"job_id", "kind"} {
		if !hasKey(rl.shared, key) {
			t.Errorf("logger never received key %q via With; mods count = %d", key, len(*rl.shared))
		}
	}
}

// TestHandle_RejectsMultipleTickets: EXECUTION operates on a single
// ticket; the worker must surface a payload error for any other shape.
func TestHandle_RejectsMultipleTickets(t *testing.T) {
	h := New(nil, nil, nil, nil, nil)
	res, err := h.Handle(context.Background(), job.Job{
		ID: "j", Kind: job.KindExecution,
		Payload: []byte(`{"tickets":["a","b"]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != job.LogStatusFailed {
		t.Errorf("status = %q, want Failed", res.Status)
	}
	if !strings.Contains(res.Note, "exactly one ticket") {
		t.Errorf("note = %q", res.Note)
	}
}
