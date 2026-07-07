package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/ports/output"
)

var _ output.OrganizationLogoPointer = (*Repository)(nil)

func (r *Repository) GetLogoObjectID(ctx context.Context, organizationID string) (string, error) {
	var objectID sql.NullString
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT logo_object_id FROM org_organizations WHERE id = $1 AND deleted_at IS NULL`, organizationID,
	).Scan(&objectID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("query organization logo pointer: %w", err)
	}
	return objectID.String, nil
}

func (r *Repository) SetLogoObjectID(ctx context.Context, organizationID string, objectID *string) error {
	if _, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE org_organizations SET logo_object_id = $2 WHERE id = $1 AND deleted_at IS NULL`,
		organizationID, objectID,
	); err != nil {
		return fmt.Errorf("set organization logo pointer: %w", err)
	}
	return nil
}
