package listprojectroles

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	prjRoles output.ProjectRoleRepository
}

func NewUseCase(prjRoles output.ProjectRoleRepository) *UseCase {
	return &UseCase{prjRoles: prjRoles}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	roles, err := uc.prjRoles.ListRoles(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("list roles: %w", err)
	}

	out := make([]RoleWithPermissions, 0, len(roles))
	for _, role := range roles {
		perms, err := uc.prjRoles.GetPermissions(ctx, role.ID)
		if err != nil {
			return Response{}, fmt.Errorf("get permissions for %s: %w", role.Name, err)
		}
		out = append(out, RoleWithPermissions{Role: role, Permissions: perms})
	}

	return Response{Roles: out}, nil
}
