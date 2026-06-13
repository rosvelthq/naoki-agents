package update

import (
	"context"
	"fmt"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" || cmd.AccountID == "" {
		return Response{}, fmt.Errorf("project id and account id are required")
	}
	if cmd.RoleName == "" {
		return Response{}, fmt.Errorf("role is required")
	}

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
