package evaluated

import (
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
)

type Payload struct {
	DisplayMessage   string `json:"display_message"`
	TechnicalMessage string `json:"technical_message"`
	Verdict          string `json:"verdict"`
	Effort           string `json:"effort,omitempty"`
	Confidence       int    `json:"confidence"`

	// legacy read path for pre-migration event payloads
	Complexity string `json:"complexity,omitempty"`
}

func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("evaluated payload: %w", err)
	}
	if p.Effort == "" && p.Complexity != "" {
		if e, err := ticket.ParseEffort(p.Complexity); err == nil {
			p.Effort = string(e)
		} else {
			p.Effort = p.Complexity
		}
	}
	if p.Verdict != "" {
		if v, err := ticket.ParseEvaluationVerdict(p.Verdict); err == nil {
			p.Verdict = string(v)
		}
	}
	return p, nil
}

func DisplayMessage(raw []byte) string {
	p, err := DecodePayload(raw)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(p.DisplayMessage)
}

func TechnicalMessage(raw []byte) string {
	p, err := DecodePayload(raw)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(p.TechnicalMessage)
}
