package helpers

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Payload is the JSON shape the enqueuing use case writes into
// job.Job.Payload for EVALUATION jobs.
//
// It carries only references — the worker resolves the full topology
// (project, repos, installation tokens, branches) from the domain at
// Execute time. Two reasons:
//
//   - Security/blast-radius: a queue row should not embed installation IDs
//     or repo topology that would let a leaked SELECT * dump tenant shape.
//   - Freshness: a job that is queued before a repo move should run against
//     the topology in effect *when the worker picks it up*, not a stale
//     snapshot from enqueue time.
//
// Fat per-job context (e.g. an evaluation Summary consumed by a downstream
// EXECUTION job) is referenced by UUID via SummaryRef into the
// `ticket_evaluations` table — never inlined here.
type Payload struct {
	// Tickets is the list of ticket UUIDs this evaluation applies to.
	// v1 enforces len == 1 for the initial evaluation; len > 1 is
	// reserved for follow-up evaluations after a CodeReview blocker
	// where the prior context already exists.
	Tickets []string `json:"tickets"`

	// SummaryRef is an optional pointer into ticket_evaluations.id for
	// jobs that consume a prior evaluation's summary (Decomposition,
	// Execution). Empty for the initial evaluation kind.
	SummaryRef *string `json:"summary_ref,omitempty"`
}

// DecodePayload parses raw bytes from job.Job.Payload and validates it.
// Exported so the driving worker adapter can digest the queue row before
// constructing a [Command] — the use case never sees job.Payload bytes.
func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("decode payload: %w", err)
	}
	if len(p.Tickets) == 0 {
		return Payload{}, errors.New("payload.tickets must be non-empty")
	}
	return p, nil
}
