package evaluated

import (
	"encoding/json"
	"fmt"
	"strings"
)

type Payload struct {
	DisplayMessage   string `json:"display_message"`
	TechnicalMessage string `json:"technical_message"`
	Verdict          string `json:"verdict"`
	Complexity       string `json:"complexity,omitempty"`
	Confidence       int    `json:"confidence"`
}

func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("evaluated payload: %w", err)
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
