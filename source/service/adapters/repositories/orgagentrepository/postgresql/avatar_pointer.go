package postgresql

import (
	"context"
	"database/sql"
	"fmt"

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

func (r *Repository) SetAgentAvatarObjectID(ctx context.Context, organizationID, agentID string, objectID *string) error {
	if _, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE org_agents SET avatar_object_id = $3 WHERE organization_id = $1 AND id = $2`,
		organizationID, agentID, objectID,
	); err != nil {
		return fmt.Errorf("set agent avatar pointer: %w", err)
	}
	return nil
}
