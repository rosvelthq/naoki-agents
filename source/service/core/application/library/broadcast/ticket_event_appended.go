package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type TicketEventAppended struct {
	TicketID       string
	AppendRecordID string
	EventKind      string
	Status         string
	JobID          string
	CreatedAt      string
	Payload        json.RawMessage
}

var _ interfaces.BroadcastEnvelope = TicketEventAppended{}

func (m TicketEventAppended) Channels() []string {
	return []string{"ticket:" + m.TicketID}
}

func (m TicketEventAppended) ID() string { return "" }

func (m TicketEventAppended) Kind() string { return broadcastenvelope.KindTicketEventAppended }

func (m TicketEventAppended) Data() []byte {
	payload := m.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	type wire struct {
		TicketID       string          `json:"ticket_id"`
		AppendRecordID string          `json:"append_record_id"`
		EventKind      string          `json:"event_kind"`
		Status         string          `json:"status"`
		JobID          string          `json:"job_id,omitempty"`
		CreatedAt      string          `json:"created_at"`
		Payload        json.RawMessage `json:"payload"`
	}
	b, err := json.Marshal(wire{
		TicketID:       m.TicketID,
		AppendRecordID: m.AppendRecordID,
		EventKind:      m.EventKind,
		Status:         m.Status,
		JobID:          m.JobID,
		CreatedAt:      m.CreatedAt,
		Payload:        payload,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
