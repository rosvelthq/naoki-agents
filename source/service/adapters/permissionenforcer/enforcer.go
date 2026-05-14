package permissionenforcer

import (
	"context"
	"fmt"

	"naokiagents/service/core/ports/output"
)

var _ output.PermissionEnforcer = (*Enforcer)(nil)

type Enforcer struct {
	orgs       output.OrganizationRepository
	orgRoles   output.OrgRoleRepository
	projects   ProjectOrgLookup
	prjMembers output.ProjectMemberRepository
	prjRoles   output.ProjectRoleRepository
}

// ProjectOrgLookup is the subset of ProjectRepository needed by the enforcer.
type ProjectOrgLookup interface {
	GetOrgIDByProjectID(ctx context.Context, projectID string) (string, error)
}

func New(
	orgs output.OrganizationRepository,
	orgRoles output.OrgRoleRepository,
	projects ProjectOrgLookup,
	prjMembers output.ProjectMemberRepository,
	prjRoles output.ProjectRoleRepository,
) *Enforcer {
	return &Enforcer{
		orgs:       orgs,
		orgRoles:   orgRoles,
		projects:   projects,
		prjMembers: prjMembers,
		prjRoles:   prjRoles,
	}
}

// Can checks org-level permissions.
func (e *Enforcer) Can(ctx context.Context, accountID, organizationID, resource, action string) error {
	// 1. Check if owner → allow everything
	member, err := e.orgs.GetMember(ctx, organizationID, accountID)
	if err != nil {
		return fmt.Errorf("get member: %w", err)
	}
	if member == nil {
		return output.ErrForbidden
	}
	if member.IsOrganizationOwner {
		return nil
	}

	// 2. Check role-based permissions
	if member.RoleID == nil {
		return output.ErrForbidden
	}
	perms, err := e.orgRoles.GetPermissions(ctx, *member.RoleID)
	if err != nil {
		return fmt.Errorf("get permissions: %w", err)
	}
	for _, p := range perms {
		if p.Resource == resource && p.Action == action {
			return nil
		}
	}
	return output.ErrForbidden
}

// CanInProject checks project-level permissions.
func (e *Enforcer) CanInProject(ctx context.Context, accountID, projectID, resource, action string) error {
	// 1. Get the project's organization
	orgID, err := e.projects.GetOrgIDByProjectID(ctx, projectID)
	if err != nil {
		return fmt.Errorf("get project org: %w", err)
	}
	if orgID == "" {
		return output.ErrProjectNotFound
	}

	// 2. If the account is org owner → allow everything
	member, err := e.orgs.GetMember(ctx, orgID, accountID)
	if err != nil {
		return fmt.Errorf("get member: %w", err)
	}
	if member != nil && member.IsOrganizationOwner {
		return nil
	}

	// 3. Check project role permissions
	prjMember, err := e.prjMembers.Get(ctx, projectID, accountID)
	if err != nil {
		return fmt.Errorf("get project member: %w", err)
	}
	if prjMember == nil {
		return output.ErrForbidden
	}

	perms, err := e.prjRoles.GetPermissions(ctx, prjMember.RoleID)
	if err != nil {
		return fmt.Errorf("get project permissions: %w", err)
	}
	for _, p := range perms {
		if p.Resource == resource && p.Action == action {
			return nil
		}
	}
	return output.ErrForbidden
}

// IsOwner returns true if the account is an organization owner.
func (e *Enforcer) IsOwner(ctx context.Context, accountID, organizationID string) (bool, error) {
	member, err := e.orgs.GetMember(ctx, organizationID, accountID)
	if err != nil {
		return false, fmt.Errorf("get member: %w", err)
	}
	if member == nil {
		return false, nil
	}
	return member.IsOrganizationOwner, nil
}
