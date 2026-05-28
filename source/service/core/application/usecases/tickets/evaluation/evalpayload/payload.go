// Package evalpayload is the shared JSON shape for TICKETS_EVALUATION job
// payloads. It lives outside process so enqueue and other packages can
// marshal without importing the process use case (avoids import cycles).
package evalpayload

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Payload is written into job.Job.Payload for evaluation jobs.
type Payload struct {
	Tickets    []string `json:"tickets"`
	SummaryRef *string  `json:"summary_ref,omitempty"`
}

// DecodePayload parses and validates queue payload bytes.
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
