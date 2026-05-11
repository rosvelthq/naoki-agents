// Package ticketevent is the append-only structured event log of a
// ticket. Each row is one outcome of a worker run (or a manual move),
// with `Payload` being a JSON document whose shape is dictated by `Kind`.
package ticketevent

import (
	"encoding/json"
	"time"
)

type Kind string

const (
	KindEvaluated     Kind = "EVALUATED"
	KindExecuted      Kind = "EXECUTED"
	KindDecomposed    Kind = "DECOMPOSED"
	KindPreviewBooted Kind = "PREVIEW_BOOTED"
	KindStatusUpdated Kind = "STATUS_UPDATED"
)

type Status string

const (
	StatusSucceeded Status = "SUCCEEDED"
	StatusFailed    Status = "FAILED"
	StatusInfo      Status = "INFO"
)

type Event struct {
	ID        string
	TicketID  string
	Kind      Kind
	Status    Status
	Payload   json.RawMessage
	CreatedAt time.Time
}
