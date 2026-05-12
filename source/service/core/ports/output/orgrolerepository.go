package output

import (
	"context"

	"naokiagents/service/core/domain/organization"
)

type OrgRoleRepository interface {
	ListRoles(ctx context.Context) ([]organization.Role, error)
	GetRoleByName(ctx context.Context, name string) (*organization.Role, error)
	GetPermissions(ctx context.Context, roleID string) ([]organization.Permission, error)
}
