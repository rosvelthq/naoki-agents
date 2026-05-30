// Package payload is the JSON shape for DECOMPOSITION job payloads.
package payload

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Payload is persisted in job.Job.Payload for decomposition jobs.
type Payload struct {
	TicketID      string `json:"ticket_id"`
	EvaluationRef string `json:"evaluation_ref"`
}

// DecodePayload parses raw bytes from job.Job.Payload.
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
