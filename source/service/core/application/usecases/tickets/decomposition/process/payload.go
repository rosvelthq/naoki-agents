package process

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Payload is the JSON shape persisted in job.Job.Payload for
// DECOMPOSITION jobs. It mirrors processevaluation.Payload — references
// only, never inlined topology — but is defined here to avoid a
// usecase-to-usecase import. If a third worker grows the same shape, lift
// these into a shared `flowpayload` package.
type Payload struct {
	// TicketID is the parent ticket that this decomposition splits.
	TicketID string `json:"ticket_id"`

	// EvaluationRef is the ticket_evaluations.id row whose COMPLEX
	// verdict triggered this decomposition. Required — the use case
	// loads it for the prompt and to enforce the COMPLEX guard.
	EvaluationRef string `json:"evaluation_ref"`
}

// DecodePayload parses raw bytes from job.Job.Payload and validates it.
// Exported so the driving worker adapter can digest the queue row before
// constructing a [Command].
func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("decode payload: %w", err)
	}
	if p.TicketID == "" {
		return Payload{}, errors.New("payload.ticket_id is required")
	}
	if p.EvaluationRef == "" {
		return Payload{}, errors.New("payload.evaluation_ref is required")
	}
	return p, nil
}
