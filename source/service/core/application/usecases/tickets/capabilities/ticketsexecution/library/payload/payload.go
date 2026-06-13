// Package payload is the JSON shape for TICKETS_EXECUTION job payloads.
// Shared by the worker adapter and enqueue paths (mirrors evaluation/library/payload).
package payload

import (
	"encoding/json"
	"errors"
	"fmt"

	evalpayload "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library/payload"
)

// Payload is written into job.Job.Payload for execution jobs.
type Payload struct {
	TicketID      string  `json:"ticket_id"`
	EvaluationRef *string `json:"evaluation_ref,omitempty"`
}

// DecodePayload parses and validates queue payload bytes. Accepts the
// canonical shape (ticket_id) and the legacy evaluation shape (tickets +
// summary_ref) for jobs already in the queue.
func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("decode payload: %w", err)
	}
	if p.TicketID != "" {
		return p, nil
	}

	legacy, err := evalpayload.DecodePayload(raw)
	if err != nil {
		return Payload{}, err
	}
	if len(legacy.Tickets) != 1 {
		return Payload{}, errors.New("payload: execution requires exactly one ticket")
	}
	return Payload{
		TicketID:      legacy.Tickets[0],
		EvaluationRef: legacy.SummaryRef,
	}, nil
}
