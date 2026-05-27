package helpers

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type TicketCreated struct {
	Tracker  string
	TicketID string
}

var _ interfaces.BroadcastEnvelope = TicketCreated{}

func (m TicketCreated) Channels() []string {
	return []string{"tracker:" + m.Tracker}
}

func (m TicketCreated) ID() string { return "" }

func (m TicketCreated) Kind() string { return broadcastenvelope.KindTicketCreated }

func (m TicketCreated) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"ticket_id": m.TicketID,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
