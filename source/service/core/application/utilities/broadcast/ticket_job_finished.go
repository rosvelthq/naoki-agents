package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type TicketJobFinished struct {
	TicketIDs []string
	JobID     string
	JobKind   string
	Result    string
}

var _ interfaces.BroadcastEnvelope = TicketJobFinished{}

func (m TicketJobFinished) Channels() []string {
	return TicketJobChannels(m.TicketIDs)
}

func (m TicketJobFinished) ID() string { return "" }

func (m TicketJobFinished) Kind() string { return broadcastenvelope.KindTicketJobFinished }

func (m TicketJobFinished) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"jobId":   m.JobID,
		"jobKind": m.JobKind,
		"result":  m.Result,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
