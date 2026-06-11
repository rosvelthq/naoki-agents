package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
	"naokiagents/service/infrastructure/postgresql"
)

func (r *Repository) Create(ctx context.Context, agent organization.Agent) (string, error) {
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO org_agents (organization_id, name, description, status, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id`,
		agent.OrganizationID, agent.Name, agent.Description, string(agent.Status),
		agent.CreatedAt, agent.UpdatedAt,
	).Scan(&id)
	if err != nil {
		if postgresql.IsUniqueViolation(err) {
			return "", organization.ErrCatalogNameTaken
		}
		return "", fmt.Errorf("insert org agent: %w", err)
	}
	return id, nil
}
