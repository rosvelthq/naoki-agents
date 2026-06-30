package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.VCSRepositoryLinkLookup = (*PlatformLookup)(nil)

// PlatformLookup resolves link rows without organization scope (webhooks, platform paths).
type PlatformLookup struct {
	pg *postgresql.Client
}

func NewPlatformLookup(pg *postgresql.Client) *PlatformLookup {
	return &PlatformLookup{pg: pg}
}

func (r *PlatformLookup) ListOrganizationIDsByRepositoryID(ctx context.Context, repositoryID string) ([]string, error) {
	if repositoryID == "" {
		return nil, fmt.Errorf("repository_id is required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT DISTINCT organization_id FROM vcs_links WHERE repository_id = $1 ORDER BY organization_id`,
		repositoryID,
	)
	if err != nil {
		return nil, fmt.Errorf("list organizations by repository: %w", err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var orgID string
		if err := rows.Scan(&orgID); err != nil {
			return nil, fmt.Errorf("scan organization id: %w", err)
		}
		out = append(out, orgID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list organizations by repository: %w", err)
	}
	return out, nil
}
