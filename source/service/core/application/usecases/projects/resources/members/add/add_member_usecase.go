package add

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

type projectOrgLookup interface {
	GetByID(ctx context.Context, projectID string) (*project.Project, error)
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
