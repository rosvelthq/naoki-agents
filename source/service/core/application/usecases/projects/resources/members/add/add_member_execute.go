package add

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" || cmd.AccountID == "" {
		return Response{}, fmt.Errorf("project id and account id are required")
	}

	// Verify the account belongs to the project's organization.
	orgID, err := uc.projects.GetOrgIDByProjectID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project org: %w", err)
	}
	if orgID == "" {
		return Response{}, fmt.Errorf("project not found")
	}
	isMember, err := uc.orgs.IsMember(ctx, cmd.AccountID, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("check org membership: %w", err)
	}
	if !isMember {
		return Response{}, fmt.Errorf("account is not a member of the organization")
	}

	// Default to member role
	roleName := cmd.RoleName
	if roleName == "" {
		roleName = "member"
	}
	role, err := uc.prjRoles.GetRoleByName(ctx, roleName)
	if err != nil {
		return Response{}, fmt.Errorf("get role: %w", err)
	}
	if role == nil {
		return Response{}, fmt.Errorf("unknown role: %s", roleName)
	}

	m := project.Member{
		ProjectID: cmd.ProjectID,
		AccountID: cmd.AccountID,
		RoleID:    role.ID,
	}
	if err := uc.prjMembers.Add(ctx, m); err != nil {
		return Response{}, fmt.Errorf("add project member: %w", err)
	}

	return Response{Member: m}, nil
}
