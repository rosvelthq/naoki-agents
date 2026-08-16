package permissionenforcer_test

import (
	"context"
	"testing"

	"naokiagents/service/adapters/permissionenforcer"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

func TestCan_OwnerBypassesAll(t *testing.T) {
	orgs := &stubOrgRepo{
		member: &organization.Member{
			IsOrganizationOwner: true,
		},
	}
	e := permissionenforcer.New(orgs, nil, nil, nil, nil)
	err := e.Can(context.Background(), "a-1", "o-1", "organization", "delete")
	if err != nil {
		t.Fatalf("owner should bypass: %v", err)
	}
}

func TestCan_NoMemberReturnsForbidden(t *testing.T) {
	orgs := &stubOrgRepo{member: nil}
	e := permissionenforcer.New(orgs, nil, nil, nil, nil)
	err := e.Can(context.Background(), "a-1", "o-1", "organization", "update")
	if err == nil {
		t.Fatal("expected forbidden")
	}
}

func TestCan_RoleWithPermission(t *testing.T) {
	roleID := "r-member"
	orgs := &stubOrgRepo{
		member: &organization.Member{
			IsOrganizationOwner: false,
			RoleID:              &roleID,
		},
	}
	orgRoles := &stubOrgRoleRepo{
		perms: []organization.Permission{
			{Resource: "projects", Action: "create"},
		},
	}
	e := permissionenforcer.New(orgs, orgRoles, nil, nil, nil)
	err := e.Can(context.Background(), "a-1", "o-1", "projects", "create")
	if err != nil {
		t.Fatalf("member with projects:create should be allowed: %v", err)
	}
}

func TestCan_RoleWithoutPermission(t *testing.T) {
	roleID := "r-member"
	orgs := &stubOrgRepo{
		member: &organization.Member{
			IsOrganizationOwner: false,
			RoleID:              &roleID,
		},
	}
	orgRoles := &stubOrgRoleRepo{
		perms: []organization.Permission{
			{Resource: "projects", Action: "create"},
		},
	}
	e := permissionenforcer.New(orgs, orgRoles, nil, nil, nil)
	err := e.Can(context.Background(), "a-1", "o-1", "organization", "delete")
	if err == nil {
		t.Fatal("expected forbidden for org:delete")
	}
}

func TestCanInProject_OwnerBypasses(t *testing.T) {
	orgs := &stubOrgRepo{
		member: &organization.Member{
			IsOrganizationOwner: true,
		},
	}
	projects := &stubProjectRepo{project: &project.Project{ID: "p-1", OrganizationID: "o-1"}}
	e := permissionenforcer.New(orgs, nil, projects, nil, nil)
	err := e.CanInProject(context.Background(), "a-1", "p-1", "tickets", "delete")
	if err != nil {
		t.Fatalf("org owner should bypass project check: %v", err)
	}
}

func TestCanInProject_ProjectRoleCheck(t *testing.T) {
	orgs := &stubOrgRepo{
		member: &organization.Member{
			IsOrganizationOwner: false,
		},
	}
	projects := &stubProjectRepo{project: &project.Project{ID: "p-1", OrganizationID: "o-1"}}
	prjMembers := &stubPrjMemberRepo{
		member: &project.Member{RoleID: "r-admin"},
	}
	prjRoles := &stubPrjRoleRepo{
		perms: []project.Permission{
			{Resource: "tickets", Action: "create"},
			{Resource: "tickets", Action: "update"},
		},
	}
	e := permissionenforcer.New(orgs, nil, projects, prjMembers, prjRoles)
	err := e.CanInProject(context.Background(), "a-1", "p-1", "tickets", "create")
	if err != nil {
		t.Fatalf("project member should be allowed: %v", err)
	}
}

func TestIsOwner(t *testing.T) {
	orgs := &stubOrgRepo{
		member: &organization.Member{
			IsOrganizationOwner: true,
		},
	}
	e := permissionenforcer.New(orgs, nil, nil, nil, nil)
	ok, err := e.IsOwner(context.Background(), "a-1", "o-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("expected owner")
	}
}

// Stubs

type stubOrgRepo struct {
	member *organization.Member
}

func (s *stubOrgRepo) GetMember(_ context.Context, _, _ string) (*organization.Member, error) {
	return s.member, nil
}

// Remaining methods to satisfy output.OrganizationRepository
func (s *stubOrgRepo) Create(_ context.Context, _ organization.Organization) (string, error) {
	return "", nil
}
func (s *stubOrgRepo) GetByID(_ context.Context, _ string) (*organization.Organization, error) {
	return nil, nil
}
func (s *stubOrgRepo) GetOrganizationIDByToken(_ context.Context, _ string) (string, error) {
	return "", nil
}
func (s *stubOrgRepo) CountActiveMembers(context.Context, string) (int64, error) { return 0, nil }
func (s *stubOrgRepo) Update(_ context.Context, _ organization.Organization) error { return nil }
func (s *stubOrgRepo) Delete(_ context.Context, _ string) error                    { return nil }
func (s *stubOrgRepo) HasActiveProjects(_ context.Context, _ string) (bool, error) { return false, nil }
func (s *stubOrgRepo) AddMember(_ context.Context, _, _ string) error              { return nil }
func (s *stubOrgRepo) IsMember(_ context.Context, _, _ string) (bool, error)       { return true, nil }
func (s *stubOrgRepo) ListMembers(_ context.Context, _ string) ([]organization.Member, error) {
	return nil, nil
}
func (s *stubOrgRepo) UpdateMember(_ context.Context, _ organization.Member) error { return nil }
func (s *stubOrgRepo) RemoveMember(_ context.Context, _, _ string) error           { return nil }
func (s *stubOrgRepo) CountOwners(_ context.Context, _ string) (int, error)        { return 1, nil }
func (s *stubOrgRepo) ListByAccount(_ context.Context, _ string) ([]organization.OrganizationWithMembership, error) {
	return nil, nil
}

var _ output.OrganizationRepository = (*stubOrgRepo)(nil)

type stubOrgRoleRepo struct {
	perms []organization.Permission
}

func (s *stubOrgRoleRepo) ListRoles(_ context.Context) ([]organization.Role, error) { return nil, nil }
func (s *stubOrgRoleRepo) GetRoleByName(_ context.Context, _ string) (*organization.Role, error) {
	return nil, nil
}
func (s *stubOrgRoleRepo) GetPermissions(_ context.Context, _ string) ([]organization.Permission, error) {
	return s.perms, nil
}

var _ output.OrgRoleRepository = (*stubOrgRoleRepo)(nil)

type stubProjectRepo struct {
	project *project.Project
}

func (s *stubProjectRepo) GetByID(_ context.Context, _ string) (*project.Project, error) {
	return s.project, nil
}
func (s *stubProjectRepo) Create(_ context.Context, _ project.Project) (string, error) {
	return "", nil
}
func (s *stubProjectRepo) List(_ context.Context, _, _ int) ([]project.Summary, int, error) {
	return nil, 0, nil
}
func (s *stubProjectRepo) Update(_ context.Context, _, _ string) error { return nil }
func (s *stubProjectRepo) Delete(_ context.Context, _ string) error    { return nil }
func (s *stubProjectRepo) CountByOrganization(context.Context, string) (int64, error) {
	return 0, nil
}

var _ output.ProjectRepository = (*stubProjectRepo)(nil)

type stubPrjMemberRepo struct {
	member *project.Member
}

func (s *stubPrjMemberRepo) Get(_ context.Context, _, _ string) (*project.Member, error) {
	return s.member, nil
}
func (s *stubPrjMemberRepo) Add(_ context.Context, _ project.Member) error             { return nil }
func (s *stubPrjMemberRepo) Remove(_ context.Context, _, _ string) error               { return nil }
func (s *stubPrjMemberRepo) RemoveByOrganization(_ context.Context, _ string) error { return nil }
func (s *stubPrjMemberRepo) List(_ context.Context, _ string) ([]project.Member, error) {
	return nil, nil
}
func (s *stubPrjMemberRepo) Update(_ context.Context, _ project.Member) error { return nil }

var _ output.ProjectMemberRepository = (*stubPrjMemberRepo)(nil)

type stubPrjRoleRepo struct {
	perms []project.Permission
}

func (s *stubPrjRoleRepo) ListRoles(_ context.Context) ([]project.Role, error) { return nil, nil }
func (s *stubPrjRoleRepo) GetRoleByName(_ context.Context, _ string) (*project.Role, error) {
	return nil, nil
}
func (s *stubPrjRoleRepo) GetPermissions(_ context.Context, _ string) ([]project.Permission, error) {
	return s.perms, nil
}

var _ output.ProjectRoleRepository = (*stubPrjRoleRepo)(nil)
