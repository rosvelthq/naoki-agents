package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) ListConversations(ctx context.Context, orgID, accountID string, archived bool) ([]chat.Conversation, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `
		SELECT id, organization_id, title, created_by, created_at, updated_at,
		       archived_at, current_send_id, current_send_account_id, current_send_started_at
		FROM cht_conversations
		WHERE organization_id = $1
		  AND created_by = $2
		  AND (($3::boolean = true AND archived_at IS NOT NULL)
		    OR ($3::boolean = false AND archived_at IS NULL))
		ORDER BY updated_at DESC
	`, orgID, accountID, archived)
	if err != nil {
		return nil, fmt.Errorf("list chat conversations: %w", err)
	}
	defer rows.Close()

	var out []chat.Conversation
	for rows.Next() {
		conv, err := scanConversation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan chat conversation: %w", err)
		}
		out = append(out, conv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate chat conversations: %w", err)
	}
	return out, nil
}
