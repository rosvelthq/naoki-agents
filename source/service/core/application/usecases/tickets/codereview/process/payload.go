package process

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Payload is the JSON shape written into job.Job.Payload for CODE_REVIEW jobs.
// VCS routing fields are always required so the process step can fetch the PR
// diff without any extra DB lookups. Ticket context is optional: execution-
// triggered reviews populate both fields; webhook-triggered reviews omit them.
type Payload struct {
	// VCS routing — required for every CODE_REVIEW job.
	InstallationID string `json:"installation_id"`
	RepoFullName   string `json:"repo_full_name"`
	PRNumber       int    `json:"pr_number"`

	// Ticket context — present when enqueued by execution/publish; absent for
	// webhook-triggered reviews.
	TicketID  string `json:"ticket_id,omitempty"`
	AttemptID string `json:"attempt_id,omitempty"`
}

// DecodePayload parses raw bytes from job.Job.Payload and validates the
// required VCS routing fields.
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
