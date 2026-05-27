package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

// TicketRelationChanged is emitted when a ticket relation is added or removed.
type TicketRelationChanged struct {
	Tracker      string
	TicketID     string
	Action       string // ADDED | REMOVED
	RelationType string
	RelationID   string
	PeerTicketID string
}

var _ interfaces.BroadcastEnvelope = TicketRelationChanged{}

func (m TicketRelationChanged) Channels() []string {
	return []string{"tracker:" + m.Tracker}
}

func (m TicketRelationChanged) ID() string { return "" }

func (m TicketRelationChanged) Kind() string { return broadcastenvelope.KindTicketRelationChanged }

func (m TicketRelationChanged) Data() []byte {
	b, err := json.Marshal(map[string]any{
		"ticket_id":      m.TicketID,
		"action":         m.Action,
		"relation_type":  m.RelationType,
		"relation_id":    m.RelationID,
		"peer_ticket_id": m.PeerTicketID,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
