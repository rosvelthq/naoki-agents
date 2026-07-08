package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase lists the organization's MCP server catalog with metadata,
// scope flags and linked project ids — never resolved header values.
// The connection store (optional) supplies the computed status.
type UseCase struct {
	repo        output.MCPServerRepository
	connections output.MCPConnectionStore
}

func NewUseCase(repo output.MCPServerRepository, connections output.MCPConnectionStore) *UseCase {
	return &UseCase{repo: repo, connections: connections}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
