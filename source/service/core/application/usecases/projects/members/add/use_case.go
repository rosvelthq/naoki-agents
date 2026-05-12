package addprojectmember

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	prjMembers output.ProjectMemberRepository
	prjRoles   output.ProjectRoleRepository
	orgs       output.OrganizationRepository
}

func NewUseCase(
	prjMembers output.ProjectMemberRepository,
	prjRoles output.ProjectRoleRepository,
	orgs output.OrganizationRepository,
) *UseCase {
	return &UseCase{prjMembers: prjMembers, prjRoles: prjRoles, orgs: orgs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" || cmd.AccountID == "" {
		return Response{}, fmt.Errorf("project id and account id are required")
	}

	// Default to member role
	roleName := cmd.RoleID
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
