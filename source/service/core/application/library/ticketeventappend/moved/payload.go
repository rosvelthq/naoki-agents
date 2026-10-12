package moved

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Snapshot is the status a ticket left or reached.
type Snapshot struct {
	Status    string `json:"status"`
	Substatus string `json:"substatus,omitempty"`
}

// Payload is a MOVED event: one status change, who made it and why.
type Payload struct {
	From       Snapshot `json:"from"`
	To         Snapshot `json:"to"`
	ActorKind  string   `json:"actor_kind,omitempty"`
	ActorName  string   `json:"actor_name,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	DisplayMsg string   `json:"display_message"`
}

func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("moved payload: %w", err)
	}
	return p, nil
}

// StatusLabel turns IN_PROGRESS into "In Progress".
func StatusLabel(status string) string {
	words := strings.Fields(strings.ReplaceAll(strings.ToLower(status), "_", " "))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// DisplayMessage is the line the ticket's Activity shows.
func DisplayMessage(from, to Snapshot) string {
	return fmt.Sprintf("%s → %s", label(from), label(to))
}

func label(s Snapshot) string {
	if s.Substatus != "" && s.Substatus != s.Status {
		return StatusLabel(s.Status) + " · " + StatusLabel(s.Substatus)
	}
	return StatusLabel(s.Status)
}
