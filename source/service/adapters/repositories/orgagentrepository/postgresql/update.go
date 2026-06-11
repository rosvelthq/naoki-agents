package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) Update(ctx context.Context, agent organization.Agent) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE org_agents SET name = $1, description = $2, status = $3, updated_at = $4
		 WHERE id = $5 AND organization_id = $6`,
		agent.Name, agent.Description, string(agent.Status), agent.UpdatedAt, agent.ID, agent.OrganizationID,
	)
	if err != nil {
		return fmt.Errorf("update org agent: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("org agent not found: %s", agent.ID)
	}
	return nil
}
