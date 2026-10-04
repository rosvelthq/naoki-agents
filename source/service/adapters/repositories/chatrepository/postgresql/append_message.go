package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/adapters/repositories/conversationsbridge"
	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

func (r *Repository) AppendMessage(ctx context.Context, msg chat.Message) (chat.Message, error) {
	if !msg.Role.Valid() {
		return chat.Message{}, fmt.Errorf("%w: invalid message role %q", chat.ErrInvalid, msg.Role)
	}
	state, err := r.conversations.ThreadState(ctx, conversations.GetThread{
		OrganizationID: r.org.ID(), ThreadID: msg.ConversationID,
	})
	if err != nil {
		return chat.Message{}, fmt.Errorf("append assistant message thread state: %w", mapConversationError(err))
	}
	row, err := conversationsbridge.ChatToNew(msg, conversationsbridge.TurnID(nil, state.OpenTurnID))
	if err != nil {
		return chat.Message{}, fmt.Errorf("append assistant message: %w", err)
	}
	created, err := r.conversations.Append(ctx, conversations.Append{
		OrganizationID: r.org.ID(), ThreadID: msg.ConversationID, Messages: []conversations.NewMessage{row},
	})
	if err != nil {
		return chat.Message{}, fmt.Errorf("append assistant message: %w", mapConversationError(err))
	}
	projected, err := conversationsbridge.ChatRows(created)
	if err != nil || len(projected) != 1 {
		if err == nil {
			err = fmt.Errorf("created row did not project to one chat message")
		}
		return chat.Message{}, fmt.Errorf("append assistant message: %w", err)
	}
	return projected[0], nil
}
