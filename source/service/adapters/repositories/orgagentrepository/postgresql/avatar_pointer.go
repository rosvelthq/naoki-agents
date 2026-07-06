package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

var _ output.AgentAvatarPointer = (*Repository)(nil)

func (r *Repository) GetAgentAvatarObjectID(ctx context.Context, organizationID, agentID string) (string, error) {
	var objectID sql.NullString
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT avatar_object_id FROM org_agents WHERE organization_id = $1 AND id = $2`,
		organizationID, agentID,
	).Scan(&objectID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("query agent avatar pointer: %w", err)
	}
	return objectID.String, nil
}

func (r *Repository) GetAgentAvatarObjectIDs(ctx context.Context, organizationID string, agentIDs []string) (map[string]string, error) {
	if len(agentIDs) == 0 {
		return map[string]string{}, nil
	}

	// $1 is the org scope; agent ids start at $2.
	args := make([]any, 0, len(agentIDs)+1)
	args = append(args, organizationID)
	placeholders := make([]string, len(agentIDs))
	for i, id := range agentIDs {
		args = append(args, id)
		placeholders[i] = fmt.Sprintf("$%d", i+2)
	}
	query := fmt.Sprintf(
		`SELECT id, avatar_object_id FROM org_agents
		 WHERE organization_id = $1 AND id IN (%s) AND COALESCE(avatar_object_id, '') <> ''`,
		strings.Join(placeholders, ","),
	)

	rows, err := r.pg.Conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query agent avatar pointers: %w", err)
	}
	defer rows.Close()

	out := make(map[string]string, len(agentIDs))
	for rows.Next() {
		var id, objectID string
		if err := rows.Scan(&id, &objectID); err != nil {
			return nil, fmt.Errorf("scan agent avatar pointer row: %w", err)
		}
		out[id] = objectID
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate agent avatar pointer rows: %w", err)
	}
	return out, nil
}

func (r *Repository) SetAgentAvatarObjectID(ctx context.Context, organizationID, agentID string, objectID *string) error {
	if _, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE org_agents SET avatar_object_id = $3 WHERE organization_id = $1 AND id = $2`,
		organizationID, agentID, objectID,
	); err != nil {
		return fmt.Errorf("set agent avatar pointer: %w", err)
	}
	return nil
}
