package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) GetByID(ctx context.Context, id string) (*organization.Organization, error) {
	var o organization.Organization
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, name, namespace, creator_account_id
		 FROM org_organizations
		 WHERE id = $1 AND deleted_at IS NULL`,
		id,
	).Scan(&o.ID, &o.Name, &o.Namespace, &o.CreatorAccountID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query organization: %w", err)
	}
	return &o, nil
}
