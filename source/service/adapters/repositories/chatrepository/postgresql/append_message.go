package postgresql

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) AppendMessage(ctx context.Context, msg chat.Message) (chat.Message, error) {
	if !msg.Role.Valid() {
		return chat.Message{}, fmt.Errorf("%w: invalid message role %q", chat.ErrInvalid, msg.Role)
	}

	author, kind := mapChatRole(msg.Role)
	body := chatTextBody(msg.Content)
	toolCallID := chatToolCallID(msg.Role, msg.Content)
	if msg.Role == chat.RoleToolResult && toolCallID == nil {
		return chat.Message{}, fmt.Errorf("%w: tool_result requires call_id", chat.ErrInvalid)
	}

	created, err := scanMessage(r.pg.Conn(ctx).QueryRowContext(ctx, `
		INSERT INTO thr_messages (
			organization_id, thread_id, account_id, author, message, kind,
			tool_call_id, significance, position, interrupted, chat_role, chat_content
		)
		SELECT t.organization_id, $2, $4, $5, $6, $7, $8, 'TURN',
		       COALESCE(MAX(m.position), 0) + 1, $9, $3, $10::jsonb
		FROM thr_threads t
		LEFT JOIN thr_messages m
		  ON m.organization_id = t.organization_id AND m.thread_id = t.id
		WHERE t.organization_id = $1 AND t.id = $2 AND t.type = 'ASSISTANT'
		GROUP BY t.organization_id
		RETURNING id, organization_id, thread_id, position, chat_role, account_id,
		          chat_content, created_at, interrupted
	`, r.org.ID(), msg.ConversationID, msg.Role, nullableString(msg.AccountID),
		author, body, kind, toolCallID, msg.Interrupted, []byte(msg.Content)))
	if err != nil {
		return chat.Message{}, fmt.Errorf("append assistant message: %w", err)
	}
	return created, nil
}

func mapChatRole(role chat.Role) (author string, kind string) {
	switch role {
	case chat.RoleAssistant:
		return "AGENT", "assistant"
	case chat.RoleToolResult:
		return "SYSTEM", "tool_result"
	default:
		return "USER", "prose"
	}
}

func chatTextBody(content json.RawMessage) string {
	var payload struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(content, &payload); err != nil {
		return ""
	}
	return payload.Text
}

func chatToolCallID(role chat.Role, content json.RawMessage) any {
	if role != chat.RoleToolResult {
		return nil
	}
	var payload struct {
		CallID string `json:"call_id"`
	}
	if err := json.Unmarshal(content, &payload); err != nil || payload.CallID == "" {
		return nil
	}
	return payload.CallID
}
