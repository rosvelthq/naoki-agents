package decomposed

import (
	"encoding/json"
	"fmt"
)

type Payload struct {
	DisplayMessage   string   `json:"display_message"`
	TechnicalMessage string   `json:"technical_message"`
	ParentTicketID   string   `json:"parent_ticket_id"`
	Summary          string   `json:"summary,omitempty"`
	Reasoning        string   `json:"reasoning,omitempty"`
	ChildTicketIDs   []string `json:"child_ticket_ids,omitempty"`
	Source           string   `json:"source,omitempty"`
}

func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("decomposed payload: %w", err)
	}
	return p, nil
}
