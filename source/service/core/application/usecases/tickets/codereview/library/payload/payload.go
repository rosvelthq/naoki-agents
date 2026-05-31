// Package payload is the JSON shape for CODE_REVIEW job payloads.
package payload

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Payload is persisted in job.Job.Payload for code review jobs.
type Payload struct {
	InstallationID string `json:"installation_id"`
	RepoFullName   string `json:"repo_full_name"`
	PRNumber       int    `json:"pr_number"`
	TicketID       string `json:"ticket_id,omitempty"`
	AttemptID      string `json:"attempt_id,omitempty"`
}

// DecodePayload parses raw bytes from job.Job.Payload.
func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("decode payload: %w", err)
	}
	if p.InstallationID == "" {
		return Payload{}, errors.New("payload.installation_id must be non-empty")
	}
	if p.RepoFullName == "" {
		return Payload{}, errors.New("payload.repo_full_name must be non-empty")
	}
	if p.PRNumber <= 0 {
		return Payload{}, errors.New("payload.pr_number must be positive")
	}
	return p, nil
}
