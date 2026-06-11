package dependencyhint

import (
	"encoding/json"
	"fmt"
)

type Payload struct {
	DisplayMessage  string  `json:"display_message"`
	BlockerTicketID string  `json:"blocker_ticket_id,omitempty"`
	Confidence      float64 `json:"confidence"`
	RuleKind        string  `json:"rule_kind"`
}

func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("dependency hint payload: %w", err)
	}
	return p, nil
}

func BuildPayload(blockerTicketID, ruleKind, reason string, confidence float64) Payload {
	msg := reason
	if msg == "" {
		msg = fmt.Sprintf("possible dependency on ticket %s (%s)", blockerTicketID, ruleKind)
	}
	return Payload{
		DisplayMessage:  msg,
		BlockerTicketID: blockerTicketID,
		Confidence:      confidence,
		RuleKind:        ruleKind,
	}
}
