package delete

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase removes an organization MCP server by name. Idempotent. FK
// ON DELETE CASCADE removes its connection row and project links; the
// encrypted headers live on the row itself, so they vanish with it.
type UseCase struct {
	repo output.MCPServerRepository
}

func NewUseCase(repo output.MCPServerRepository) *UseCase {
	return &UseCase{repo: repo}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
