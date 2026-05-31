package jobpayload

import (
	"encoding/json"
	"strings"
)

type ticketIDs struct {
	TicketIDs *[]string `json:"tickets,omitempty"`
	TicketID  *string   `json:"ticket_id,omitempty"`
}

func TicketIDsFromRaw(payload []byte) ([]string, error) {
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
