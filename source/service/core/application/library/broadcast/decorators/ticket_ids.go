package decorators

import (
	"encoding/json"
	"strings"
)

// ticketIDs is the JSON overlap for ticket-scoped job payloads:
// EVALUATION / EXECUTION use "tickets"; DECOMPOSITION / optional CODE_REVIEW use "ticket_id".
type ticketIDs struct {
	TicketIDs *[]string `json:"tickets,omitempty"`
	TicketID  *string   `json:"ticket_id,omitempty"`
}

// ExtractTicketIDs unmarshals payload into [ticketIDs] and returns a non-empty slice when possible.
// Extra keys in the payload are ignored.
func ExtractTicketIDs(payload []byte) ([]string, error) {
	var t ticketIDs
	if err := json.Unmarshal(payload, &t); err != nil {
		return nil, err
	}
	if t.TicketIDs != nil {
		out := make([]string, 0, len(*t.TicketIDs))
		for _, id := range *t.TicketIDs {
			id = strings.TrimSpace(id)
			if id != "" {
				out = append(out, id)
			}
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	if t.TicketID != nil {
		if id := strings.TrimSpace(*t.TicketID); id != "" {
			return []string{id}, nil
		}
	}
	return nil, nil
}
