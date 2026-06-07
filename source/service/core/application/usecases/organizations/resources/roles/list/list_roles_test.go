package list_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/organizations/resources/roles/list"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func TestExecute_ReturnsRolesWithPermissions(t *testing.T) {
	orgRls := &testutil.MockOrgRoleRepository{
		ListRolesFn: func(_ context.Context) ([]organization.Role, error) {
			return []organization.Role{{ID: "r-1", Name: "member"}}, nil
		},
		GetPermissionsFn: func(_ context.Context, roleID string) ([]organization.Permission, error) {
			if roleID != "r-1" {
				t.Fatalf("roleID = %q", roleID)
			}
			return []organization.Permission{{ID: "p-1", Resource: "org", Action: "read"}}, nil
		},
	}
	uc := list.NewUseCase(orgRls)
	resp, err := uc.Execute(context.Background(), list.Command{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Roles) != 1 || resp.Roles[0].Role.Name != "member" {
		t.Fatalf("roles = %#v", resp.Roles)
	}
	if len(resp.Roles[0].Permissions) != 1 {
		t.Fatalf("permissions = %#v", resp.Roles[0].Permissions)
	}
}

func TestExecute_ListRolesError(t *testing.T) {
	orgRls := &testutil.MockOrgRoleRepository{
		ListRolesFn: func(_ context.Context) ([]organization.Role, error) {
			return nil, testutil.ErrTest
		},
	}
	uc := list.NewUseCase(orgRls)
	_, err := uc.Execute(context.Background(), list.Command{})
	if err == nil {
		t.Fatal("expected error")
	}
}
