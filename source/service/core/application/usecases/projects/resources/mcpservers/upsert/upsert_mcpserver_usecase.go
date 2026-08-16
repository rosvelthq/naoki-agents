package upsert

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

// UseCase registers or updates an organization-scoped MCP server. Header
// literals are encrypted at rest by the repository (pgcrypto); the
// aggregate never leaves cleartext behind. No network I/O (a live probe
// is the separate `inspect` capability).
type UseCase struct {
	repo         output.MCPServerRepository
	org          input.CurrentOrganization
	entitlements interfaces.EntitlementsService
}

func NewUseCase(repo output.MCPServerRepository, org input.CurrentOrganization, entitlements interfaces.EntitlementsService) *UseCase {
	if org == nil {
		panic("upsert: current organization is required")
	}
	if entitlements == nil {
		panic("upsert: entitlements service is required")
	}
	return &UseCase{repo: repo, org: org, entitlements: entitlements}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
