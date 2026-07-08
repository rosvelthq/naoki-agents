package unlink

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase removes an explicit server↔project link. Idempotent. The server
// may still be visible to the project via is_all_projects.
type UseCase struct {
	projects output.ProjectRepository
	repo     output.MCPServerRepository
}

func NewUseCase(projects output.ProjectRepository, repo output.MCPServerRepository) *UseCase {
	return &UseCase{projects: projects, repo: repo}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
