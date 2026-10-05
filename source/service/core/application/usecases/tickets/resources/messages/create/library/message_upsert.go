package helpers

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type MessageUpsert struct {
	TicketID         string
	ThreadID         string
	MessageID        string
	MessageAuthor    string
	MessageContent   string
	MessageCreatedAt string
	// AccountID is the human who wrote the message (empty for agent and
	// system rows). message_author keeps its old mixed meaning for old clients.
	AccountID string
	// Optional agentic-chat attribution (empty on plain CRUD messages).
	ParentMessageID string
	AgentID         string
	Significance    string
}

var _ interfaces.BroadcastEnvelope = MessageUpsert{}

func (m MessageUpsert) Channels() []string {
	return []string{"ticket:" + m.TicketID}
}

func (m MessageUpsert) ID() string { return "" }

func (m MessageUpsert) Kind() string { return broadcastenvelope.KindMessageUpsert }

func (m MessageUpsert) Data() []byte {
	fields := map[string]string{
		"thread_id":          m.ThreadID,
		"message_id":         m.MessageID,
		"message_author":     m.MessageAuthor,
		"message_content":    m.MessageContent,
		"message_created_at": m.MessageCreatedAt,
	}
	if m.ParentMessageID != "" {
		fields["parent_message_id"] = m.ParentMessageID
	}
	if m.AccountID != "" {
		fields["account_id"] = m.AccountID
	}
	if m.AgentID != "" {
		fields["agent_id"] = m.AgentID
	}
	if m.Significance != "" {
		fields["significance"] = m.Significance
	}
	b, err := json.Marshal(fields)
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
