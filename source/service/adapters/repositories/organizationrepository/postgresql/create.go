package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) Create(ctx context.Context, org organization.Organization) (string, error) {
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO org_organizations (name, namespace, creator_account_id, created_at, updated_at)
		 VALUES ($1, $2, $3, now(), now())
		 RETURNING id`,
		org.Name, org.Namespace, org.CreatorAccountID,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert organization: %w", err)
	}
	return id, nil
}
