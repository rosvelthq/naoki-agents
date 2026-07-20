package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) ListConversations(ctx context.Context, accountID string, archived bool) ([]chat.Conversation, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `
		SELECT id, organization_id, title, created_by, created_at, updated_at,
		       archived_at, current_send_id, current_send_account_id, current_send_started_at
		FROM thr_threads
		WHERE organization_id = $1
		  AND type = 'ASSISTANT'
		  AND created_by = $2
		  AND (($3::boolean = true AND archived_at IS NOT NULL)
		    OR ($3::boolean = false AND archived_at IS NULL))
		ORDER BY updated_at DESC
	`, r.org.ID(), accountID, archived)
	if err != nil {
		return nil, fmt.Errorf("list assistant threads: %w", err)
	}
	defer rows.Close()

	var out []chat.Conversation
	for rows.Next() {
		conv, err := scanConversation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan assistant thread: %w", err)
		}
		out = append(out, conv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate assistant threads: %w", err)
	}
	return out, nil
}
