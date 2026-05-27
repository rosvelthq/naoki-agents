package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type TicketJobClaimed struct {
	TicketIDs []string
	JobID     string
	JobKind   string
}

var _ interfaces.BroadcastEnvelope = TicketJobClaimed{}

func (m TicketJobClaimed) Channels() []string {
	return TicketJobChannels(m.TicketIDs)
}

func (m TicketJobClaimed) ID() string { return "" }

func (m TicketJobClaimed) Kind() string { return broadcastenvelope.KindTicketJobClaimed }

func (m TicketJobClaimed) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"jobId":   m.JobID,
		"jobKind": m.JobKind,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
