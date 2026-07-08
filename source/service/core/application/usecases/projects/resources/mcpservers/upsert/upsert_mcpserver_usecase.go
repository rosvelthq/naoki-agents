package upsert

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase registers or updates an organization-scoped MCP server. Header
// literals are encrypted at rest by the repository (pgcrypto); the
// aggregate never leaves cleartext behind. No network I/O (a live probe
// is the separate `inspect` capability).
type UseCase struct {
	repo output.MCPServerRepository
}

func NewUseCase(repo output.MCPServerRepository) *UseCase {
	return &UseCase{repo: repo}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
