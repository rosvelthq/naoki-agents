package spawn

import "naokiagents/services/conversations"

func Event(c conversations.AppendSpawned) (conversations.NewMessage, error) {
	payload, err := conversations.NewPayload(conversations.EventView{
		Kind:       conversations.EventSpawned,
		TicketID:   c.TicketID,
		TicketKind: c.TicketKind,
		Name:       c.Name,
	}, nil)
	if err != nil {
		return conversations.NewMessage{}, err
	}
	row := conversations.NewMessage{Type: conversations.TypeEvent, Payload: payload}
	if err := row.Validate(); err != nil {
		return conversations.NewMessage{}, err
	}
	return row, nil
}
