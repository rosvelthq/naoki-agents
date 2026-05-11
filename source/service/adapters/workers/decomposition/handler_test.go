package decomposition

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/domain/job"
)

// TestHandle_Kind locks the queue kind so a refactor can't accidentally
// register the handler for the wrong row.
func TestHandle_Kind(t *testing.T) {
	h := New(nil, nil)
	if h.Kind() != job.KindDecomposition {
		t.Errorf("Kind() = %q, want %q", h.Kind(), job.KindDecomposition)
	}
}

// TestHandle_BadPayloadIsTerminalFailed exercises the payload-decode
// branch — the only one reachable without wiring real process / apply
// use cases. Malformed JSON must land Failed with a "payload:" prefix
// so retrying does not loop on a permanent error.
func TestHandle_BadPayloadIsTerminalFailed(t *testing.T) {
	h := New(nil, nil)

	res, err := h.Handle(context.Background(), job.Job{
		ID:      "j-1",
		Kind:    job.KindDecomposition,
		Payload: []byte("not-json"),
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

// TestHandle_PayloadMissingFields covers the secondary payload validation
// (DecodePayload returns an error for missing ticket_id / evaluation_ref).
func TestHandle_PayloadMissingFields(t *testing.T) {
	h := New(nil, nil)

	cases := []string{
		`{}`,
		`{"ticket_id":"t"}`,
		`{"evaluation_ref":"e"}`,
	}
	for i, raw := range cases {
		res, err := h.Handle(context.Background(), job.Job{
			ID: "j", Kind: job.KindDecomposition, Payload: []byte(raw),
		})
		if err != nil {
			t.Errorf("case %d: unexpected error: %v", i, err)
		}
		if res.Status != job.LogStatusFailed {
			t.Errorf("case %d: status = %q, want Failed", i, res.Status)
		}
	}
}
