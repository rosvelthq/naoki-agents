package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

// TicketMemberChanged is emitted when a person is assigned to or unassigned
// from a ticket. It notifies the affected account (as an assignee) via the
// tracker channel the workbench already subscribes to.
type TicketMemberChanged struct {
	Tracker   string
	TicketID  string
	Action    string // ADDED | REMOVED
	AccountID string
}

var _ interfaces.BroadcastEnvelope = TicketMemberChanged{}

func (m TicketMemberChanged) Channels() []string {
	return []string{"tracker:" + m.Tracker}
}

func (m TicketMemberChanged) ID() string { return "" }

func (m TicketMemberChanged) Kind() string { return broadcastenvelope.KindTicketMemberChanged }

func (m TicketMemberChanged) Data() []byte {
	b, err := json.Marshal(map[string]any{
		"ticket_id":  m.TicketID,
		"action":     m.Action,
		"account_id": m.AccountID,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
