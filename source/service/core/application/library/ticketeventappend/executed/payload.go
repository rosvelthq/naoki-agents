package executed

import (
	"encoding/json"
	"fmt"
)

type PullRequestRef struct {
	RepoKey string `json:"repo_key,omitempty"`
	Number  int    `json:"pr_number,omitempty"`
	URL     string `json:"pr_url,omitempty"`
}

type Payload struct {
	DisplayMessage   string           `json:"display_message"`
	TechnicalMessage string           `json:"technical_message"`
	AttemptID        string           `json:"attempt_id"`
	AttemptStatus    string           `json:"attempt_status"`
	StoppedReason    string           `json:"stopped_reason,omitempty"`
	FailureMessage   string           `json:"failure_message,omitempty"`
	PullRequests     []PullRequestRef `json:"pull_requests,omitempty"`
}

func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("executed payload: %w", err)
	}
	return p, nil
}

func AttemptID(raw []byte) (string, error) {
	p, err := DecodePayload(raw)
	if err != nil {
		return "", err
	}
	if p.AttemptID == "" {
		return "", fmt.Errorf("executed payload: missing attempt id")
	}
	return p.AttemptID, nil
}
