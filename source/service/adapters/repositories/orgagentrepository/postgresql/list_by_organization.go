package postgresql

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) ListByOrganization(ctx context.Context, organizationID string) ([]organization.Agent, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, name, description, status, created_at, updated_at
		 FROM org_agents WHERE organization_id = $1 ORDER BY name ASC`,
		organizationID,
	)
	if err != nil {
		return nil, fmt.Errorf("query org agents: %w", err)
	}
	defer rows.Close()

	var out []organization.Agent
	for rows.Next() {
		var (
			rowID, orgID, name, description, status string
			createdAt, updatedAt                      time.Time
		)
		if err := rows.Scan(&rowID, &orgID, &name, &description, &status, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan org agent: %w", err)
		}
		out = append(out, organization.Agent{
			ID: rowID, OrganizationID: orgID, Name: name, Description: description,
			Status: organization.AgentStatus(status), CreatedAt: createdAt, UpdatedAt: updatedAt,
		})
	}
	return out, rows.Err()
}
