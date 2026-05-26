package helpers

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type TicketEvaluated struct {
	Tracker string
	Ticket  string
	Job     string
}

var _ interfaces.BroadcastEnvelope = TicketEvaluated{}

func (m TicketEvaluated) Channels() []string { return []string{"tracker:" + m.Tracker} }

func (m TicketEvaluated) ID() string { return "" }

func (m TicketEvaluated) Kind() string { return broadcastenvelope.KindTicketEvaluated }

func (m TicketEvaluated) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"ticket_id": m.Ticket,
		"job_id":    m.Job,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
