package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

// TicketEventAppended is the broadcast envelope for tkt_events appends.
// Publishing is not wired yet; the type is kept for a future realtime feed.
type TicketEventAppended struct {
	TicketID       string
	AppendRecordID string
	EventKind      string
	Status         string
}

var _ interfaces.BroadcastEnvelope = TicketEventAppended{}

func (m TicketEventAppended) Channels() []string {
	return []string{"ticket:" + m.TicketID}
}

func (m TicketEventAppended) ID() string { return "" }

func (m TicketEventAppended) Kind() string { return broadcastenvelope.KindTicketEventAppended }

func (m TicketEventAppended) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"ticket_id":        m.TicketID,
		"append_record_id": m.AppendRecordID,
		"job_kind":         m.EventKind,
		"status":           m.Status,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
