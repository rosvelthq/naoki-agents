package demo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// seedOrganization creates the UOne org owned by accountID, or returns the
// existing row's id if an org with the same name already exists. Org names
// are not unique in the schema, but for the demo set we treat (name) as the
// natural key.
func seedOrganization(ctx context.Context, deps *wiring.Deps, accountID string) (string, error) {
	id, err := lookupOrgIDByName(ctx, deps.DB, OrgName)
	if err != nil {
		return "", err
	}
	if id == "" {
		err = deps.DB.QueryRowContext(ctx,
			`INSERT INTO org_organizations (name, namespace, creator_account_id, created_at, updated_at)
			 VALUES ($1, $2, $3, now(), now())
			 RETURNING id`,
			OrgName, "demo-"+accountID, accountID,
		).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("insert organization: %w", err)
		}
	}
	if err := wiring.EnsureOrganizationBucket(ctx, deps.DB, id); err != nil {
		return "", err
	}

	// Ensure the owning account is a member of the org (idempotent).
	if _, err := deps.DB.ExecContext(ctx,
		`INSERT INTO org_members (account_id, organization_id, is_organization_owner, created_at)
		 VALUES ($1, $2, true, now())
		 ON CONFLICT (account_id, organization_id) DO NOTHING`,
		accountID, id,
	); err != nil {
		return "", fmt.Errorf("insert account_organizations: %w", err)
	}
	return id, nil
}

// seedProject creates UOne Project in the given org, or returns the existing
// id. Unique per (organization_id, name).
func seedProject(ctx context.Context, deps *wiring.Deps, orgID string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM prj_projects WHERE organization_id = $1 AND name = $2`, orgID, ProjectName,
	).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("select project: %w", err)
	}
	err = deps.DB.QueryRowContext(ctx,
		`INSERT INTO prj_projects (name, description, organization_id, created_at, updated_at)
		 VALUES ($1, '', $2, now(), now())
		 RETURNING id`,
		ProjectName, orgID,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert project: %w", err)
	}
	return id, nil
}

// seedTracker creates the UOne Tracker as an INTERNAL tracker for the project.
// UNIQUE (project_id, alias) is the schema-level natural key.
func seedTracker(ctx context.Context, deps *wiring.Deps, orgID, projectID string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM tkt_trackers WHERE organization_id = $1 AND project_id = $2 AND alias = $3`,
		orgID, projectID, TrackerAlias,
	).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("select tracker: %w", err)
	}
	err = deps.DB.QueryRowContext(ctx,
		`INSERT INTO tkt_trackers (organization_id, project_id, name, alias, integration, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, 'INTERNAL', now(), now())
		 RETURNING id`,
		orgID, projectID, TrackerName, TrackerAlias,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert tracker: %w", err)
	}
	return id, nil
}

func lookupOrgIDByName(ctx context.Context, db *sql.DB, name string) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, `SELECT id FROM org_organizations WHERE name = $1 LIMIT 1`, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("select organization: %w", err)
	}
	return id, nil
}
