package helpers

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type TicketDeleted struct {
	Tracker  string
	TicketID string
}

var _ interfaces.BroadcastEnvelope = TicketDeleted{}

func (m TicketDeleted) Channels() []string {
	return []string{"tracker:" + m.Tracker}
}

func (m TicketDeleted) ID() string { return "" }

func (m TicketDeleted) Kind() string { return broadcastenvelope.KindTicketDeleted }

func (m TicketDeleted) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"ticket_id": m.TicketID,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
