package executed

import (
	"encoding/json"
	"fmt"
)

type PullRequestRef struct {
	RepoKey string `json:"repo_key,omitempty"`
	Number  int    `json:"pr_number,omitempty"`
	URL     string `json:"pr_url,omitempty"`
	// InstallationID is the provider-native installation id used to resolve a
	// VCSProvider for later actions (manual publish/merge). Persisting it in
	// the event log keeps the ticket's PRs fully derivable from tkt_events —
	// no separate synced table needed.
	InstallationID string `json:"installation_id,omitempty"`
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
