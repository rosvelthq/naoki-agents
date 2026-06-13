package add

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type projectOrgLookup interface {
	GetOrgIDByProjectID(ctx context.Context, projectID string) (string, error)
}

type UseCase struct {
	prjMembers output.ProjectMemberRepository
	prjRoles   output.ProjectRoleRepository
	orgs       output.OrganizationRepository
	projects   projectOrgLookup
}

func NewUseCase(
	prjMembers output.ProjectMemberRepository,
	prjRoles output.ProjectRoleRepository,
	orgs output.OrganizationRepository,
	projects projectOrgLookup,
) *UseCase {
	return &UseCase{prjMembers: prjMembers, prjRoles: prjRoles, orgs: orgs, projects: projects}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
