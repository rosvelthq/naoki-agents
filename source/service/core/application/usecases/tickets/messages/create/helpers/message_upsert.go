package helpers

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

type MessageUpsert struct {
	TicketID          string
	ThreadID          string
	MessageID         string
	MessageAuthor     string
	MessageContent    string
	MessageCreatedAt  string
}

var _ interfaces.BroadcastEnvelope = MessageUpsert{}

func (m MessageUpsert) Channels() []string {
	return []string{"ticket:" + m.TicketID}
}

func (m MessageUpsert) ID() string { return "" }

func (m MessageUpsert) Kind() string { return broadcastenvelope.KindMessageUpsert }

func (m MessageUpsert) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"thread_id":          m.ThreadID,
		"message_id":           m.MessageID,
		"message_author":       m.MessageAuthor,
		"message_content":      m.MessageContent,
		"message_created_at":   m.MessageCreatedAt,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
