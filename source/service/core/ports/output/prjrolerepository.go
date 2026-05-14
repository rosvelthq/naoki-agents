package output

import (
	"context"

	"naokiagents/service/core/domain/project"
)

type ProjectRoleRepository interface {
	ListRoles(ctx context.Context) ([]project.Role, error)
	GetRoleByName(ctx context.Context, name string) (*project.Role, error)
	GetPermissions(ctx context.Context, roleID string) ([]project.Permission, error)
}
