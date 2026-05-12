package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func (r *Repository) GetOrgIDByProjectID(ctx context.Context, projectID string) (string, error) {
	var orgID string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT organization_id FROM prj_projects WHERE id = $1`,
		projectID,
	).Scan(&orgID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("query project org: %w", err)
	}
	return orgID, nil
}
