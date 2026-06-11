package executed

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/domain/ticketexecution"
)

type Payload struct {
	DisplayMessage   string                             `json:"display_message"`
	TechnicalMessage string                             `json:"technical_message"`
	AttemptID        string                             `json:"attempt_id"`
	AttemptStatus    string                             `json:"attempt_status"`
	FailureMessage   string                             `json:"failure_message,omitempty"`
	Workspaces       []ticketexecution.WorkspaceOutcome `json:"workspaces,omitempty"`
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
