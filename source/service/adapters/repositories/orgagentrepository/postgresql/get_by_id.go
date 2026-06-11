package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) GetByID(ctx context.Context, organizationID, id string) (*organization.Agent, error) {
	var (
		rowID, orgID, name, description, status string
		createdAt, updatedAt                      time.Time
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, name, description, status, created_at, updated_at
		 FROM org_agents WHERE id = $1 AND organization_id = $2`,
		id, organizationID,
	).Scan(&rowID, &orgID, &name, &description, &status, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query org agent: %w", err)
	}
	return &organization.Agent{
		ID: rowID, OrganizationID: orgID, Name: name, Description: description,
		Status: organization.AgentStatus(status), CreatedAt: createdAt, UpdatedAt: updatedAt,
	}, nil
}
