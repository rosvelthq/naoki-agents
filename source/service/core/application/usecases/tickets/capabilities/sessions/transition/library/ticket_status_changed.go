package library

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
	"naokiagents/service/core/domain/ticket"
)

// TicketStatusChanged mirrors ticketmove broadcast so session-page transitions
// keep tracker realtime clients in sync.
type TicketStatusChanged struct {
	Tracker         string
	TicketID        string
	Status          string
	SubStatus       string
	Agentic         *ticket.Agentic
	AssignedAgentID *string
}

var _ interfaces.BroadcastEnvelope = TicketStatusChanged{}

func (m TicketStatusChanged) Channels() []string {
	return []string{
		"tracker:" + m.Tracker,
		"ticket:" + m.TicketID,
	}
}

func (m TicketStatusChanged) ID() string { return "" }

func (m TicketStatusChanged) Kind() string { return broadcastenvelope.KindTicketStatusChanged }

func (m TicketStatusChanged) Data() []byte {
	data := map[string]any{
		"ticket_id":  m.TicketID,
		"status":     m.Status,
		"sub_status": m.SubStatus,
	}
	if m.Agentic != nil {
		data["agentic"] = string(*m.Agentic)
	} else {
		data["agentic"] = nil
	}
	if m.AssignedAgentID != nil && *m.AssignedAgentID != "" {
		data["assigned_agent_id"] = *m.AssignedAgentID
	} else {
		data["assigned_agent_id"] = nil
	}
	b, err := json.Marshal(data)
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
