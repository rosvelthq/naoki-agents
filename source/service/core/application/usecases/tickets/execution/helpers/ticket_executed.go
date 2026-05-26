package helpers

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type TicketExecuted struct {
	Tracker string
	Ticket  string
	Job     string
}

var _ interfaces.BroadcastEnvelope = TicketExecuted{}

func (m TicketExecuted) Channels() []string { return []string{"tracker:" + m.Tracker} }

func (m TicketExecuted) ID() string { return "" }

func (m TicketExecuted) Kind() string { return broadcastenvelope.KindTicketExecuted }

func (m TicketExecuted) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"ticket_id": m.Ticket,
		"job_id":    m.Job,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
