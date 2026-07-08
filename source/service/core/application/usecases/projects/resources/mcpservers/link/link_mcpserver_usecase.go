package link

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase links an org MCP server to a project (explicit N:N grant). The
// project then sees the server regardless of is_all_projects. Idempotent.
type UseCase struct {
	projects output.ProjectRepository
	repo     output.MCPServerRepository
}

func NewUseCase(projects output.ProjectRepository, repo output.MCPServerRepository) *UseCase {
	return &UseCase{projects: projects, repo: repo}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
