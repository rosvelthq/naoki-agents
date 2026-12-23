// Package ticketevent is the append-only structured event log of a
// ticket. Each row is one outcome of a worker run (or a manual move),
// with `Payload` being a JSON document whose shape is dictated by `Kind`.
//
// `Kind` is an open set validated in Go (no SQL CHECK), mirroring how
// orc_jobs.kind is handled.
package ticketevent

import (
	"encoding/json"
	"time"
)

type Kind string

const (
	KindEvaluated  Kind = "EVALUATED"
	KindExecuted   Kind = "EXECUTED"
	KindDecomposed Kind = "DECOMPOSED"
	KindReviewed   Kind = "REVIEWED"

	// KindMoved replaces KindStatusUpdated. Emitted on every (status,
	// substatus, agentic) move. Payload carries from/to/actor/reason.
	KindMoved Kind = "MOVED"

	// KindOutboundPing is emitted by the outbound service after a
	// successful Notify call. Payload carries step/template/attempt.
	KindOutboundPing Kind = "OUTBOUND_PING"

	// KindDependencyHint is emitted when dependency analysis finds a
	// suggest-band conflict (no status change or relation).
	KindDependencyHint Kind = "DEPENDENCY_HINT"
)

type Status string

const (
	StatusSucceeded Status = "SUCCEEDED"
	StatusFailed    Status = "FAILED"
	StatusInfo      Status = "INFO"
)

type Event struct {
	ID             string
	OrganizationID string
	TicketID       string
	JobID          string
	Kind           Kind
	Status         Status
	Payload        json.RawMessage
	CreatedAt      time.Time
}
