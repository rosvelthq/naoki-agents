package workbench

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/scripts/service-seed/internal/wiring"
)

func applyExtraMember(ctx context.Context, deps *wiring.Deps, m ExtraMember) error {
	accountID, err := ensureAccount(ctx, deps, m.Email)
	if err != nil {
		return fmt.Errorf("account: %w", err)
	}
	if err := ensureUserIdentity(ctx, deps, accountID); err != nil {
		return fmt.Errorf("user identity: %w", err)
	}
	for _, o := range m.OrgRoles {
		orgID, err := lookupOrgIDByName(ctx, deps, o.OrgName)
		if err != nil {
			return fmt.Errorf("org %s: %w", o.OrgName, err)
		}
		if err := ensureOrgMember(ctx, deps, accountID, orgID); err != nil {
			return fmt.Errorf("org member %s: %w", o.OrgName, err)
		}
		for _, pr := range o.Projects {
			projectID, err := lookupProjectIDByOrgAndName(ctx, deps, o.OrgName, pr.ProjectName)
			if err != nil {
				return fmt.Errorf("project %s: %w", pr.ProjectName, err)
			}
			roleID, err := lookupProjectRoleID(ctx, deps, pr.Role)
			if err != nil {
				return fmt.Errorf("role %s: %w", pr.Role, err)
			}
			if err := ensureProjectMember(ctx, deps, o.OrgName, projectID, accountID, roleID); err != nil {
				return fmt.Errorf("project member %s: %w", pr.ProjectName, err)
			}
		}
	}
	return nil
}

func lookupOrgIDByName(ctx context.Context, deps *wiring.Deps, name string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM org_organizations WHERE name = $1 LIMIT 1`, name,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("organization %q not found — seed owner org fixtures first", name)
	}
	if err != nil {
		return "", fmt.Errorf("select organization: %w", err)
	}
	return id, nil
}

func lookupProjectIDByOrgAndName(ctx context.Context, deps *wiring.Deps, orgName, projectName string) (string, error) {
	orgID, err := lookupOrgIDByName(ctx, deps, orgName)
	if err != nil {
		return "", err
	}
	var id string
	err = deps.DB.QueryRowContext(ctx,
		`SELECT id FROM prj_projects WHERE organization_id = $1 AND name = $2 LIMIT 1`, orgID, projectName,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("project %q not found in org %q", projectName, orgName)
	}
	if err != nil {
		return "", fmt.Errorf("select project: %w", err)
	}
	return id, nil
}

func lookupProjectIDByName(ctx context.Context, deps *wiring.Deps, name string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM prj_projects WHERE name = $1 LIMIT 1`, name,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("project %q not found", name)
	}
	if err != nil {
		return "", fmt.Errorf("select project: %w", err)
	}
	return id, nil
}

func lookupOrgRoleID(ctx context.Context, deps *wiring.Deps, name string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM org_roles WHERE name = $1`, name,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("select org role %s: %w", name, err)
	}
	return id, nil
}

func lookupProjectRoleID(ctx context.Context, deps *wiring.Deps, name string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM prj_roles WHERE name = $1`, name,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("select project role %s: %w", name, err)
	}
	return id, nil
}

// ensureOrgMember adds a non-owner org member with the standard member role.
func ensureOrgMember(ctx context.Context, deps *wiring.Deps, accountID, orgID string) error {
	roleID, err := lookupOrgRoleID(ctx, deps, "member")
	if err != nil {
		return err
	}
	_, err = deps.DB.ExecContext(ctx,
		`INSERT INTO org_members (account_id, organization_id, is_organization_owner, role_id, status, created_at)
		 VALUES ($1, $2, false, $3, 'ACTIVE', now())
		 ON CONFLICT (account_id, organization_id) DO UPDATE SET
		    role_id = EXCLUDED.role_id,
		    status = 'ACTIVE'`,
		accountID, orgID, roleID,
	)
	if err != nil {
		return fmt.Errorf("insert org_members: %w", err)
	}
	return nil
}

func ensureProjectMember(ctx context.Context, deps *wiring.Deps, orgName, projectID, accountID, roleID string) error {
	orgID, err := lookupOrgIDByName(ctx, deps, orgName)
	if err != nil {
		return err
	}
	_, err = deps.DB.ExecContext(ctx,
		`INSERT INTO prj_members (organization_id, project_id, account_id, role_id, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now())
		 ON CONFLICT (organization_id, project_id, account_id) DO UPDATE SET
		    role_id = EXCLUDED.role_id,
		    updated_at = now()`,
		orgID, projectID, accountID, roleID,
	)
	if err != nil {
		return fmt.Errorf("insert prj_members: %w", err)
	}
	return nil
}
