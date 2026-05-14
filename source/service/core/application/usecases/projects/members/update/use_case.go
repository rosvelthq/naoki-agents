package updateprojectmember

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	prjMembers output.ProjectMemberRepository
	prjRoles   output.ProjectRoleRepository
}

func NewUseCase(
	prjMembers output.ProjectMemberRepository,
	prjRoles output.ProjectRoleRepository,
) *UseCase {
	return &UseCase{prjMembers: prjMembers, prjRoles: prjRoles}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" || cmd.AccountID == "" {
		return Response{}, fmt.Errorf("project id and account id are required")
	}
	if cmd.RoleName == "" {
		return Response{}, fmt.Errorf("role is required")
	}

	// Validate the role exists
	role, err := uc.prjRoles.GetRoleByName(ctx, cmd.RoleName)
	if err != nil {
		return Response{}, fmt.Errorf("get role: %w", err)
	}
	if role == nil {
		return Response{}, fmt.Errorf("unknown role: %s", cmd.RoleName)
	}

	member, err := uc.prjMembers.Get(ctx, cmd.ProjectID, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("get member: %w", err)
	}
	if member == nil {
		return Response{}, fmt.Errorf("member not found")
	}

	member.RoleID = role.ID
	if err := uc.prjMembers.Update(ctx, *member); err != nil {
		return Response{}, fmt.Errorf("update project member: %w", err)
	}

	return Response{Member: *member}, nil
}
