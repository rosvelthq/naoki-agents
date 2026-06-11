package reviewed

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/domain/codereview"
)

type Payload struct {
	Message   string               `json:"message"`
	AttemptID string               `json:"attempt_id,omitempty"`
	Verdict   string               `json:"verdict"`
	Score     int                  `json:"score"`
	Findings  []codereview.Finding `json:"findings,omitempty"`
}

func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("reviewed payload: %w", err)
	}
	return p, nil
}
