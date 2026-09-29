package upsert

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

// UseCase registers or updates an organization-scoped MCP server. Header
// literals are encrypted at rest by the repository (pgcrypto); the
// aggregate never leaves cleartext behind.
//
// The post-write OAuth discovery probe is optional and off by default:
// WithOAuthProbe turns it on, mirroring servers.Service.WithOAuth. With the
// probe on, RFC 9728 metadata is cached so an OAuth-capable server moves to
// needs_authorization until Connect completes; probe and store failures
// never fail the upsert. With it off, upsert does no network I/O (a live
// probe remains the separate `inspect` capability).
type UseCase struct {
	repo         output.MCPServerRepository
	org          input.CurrentOrganization
	entitlements interfaces.EntitlementsService
	// connections and oauth are set together by WithOAuthProbe, or both nil.
	connections output.MCPConnectionStore
	oauth       output.MCPOAuthClient
}

func NewUseCase(repo output.MCPServerRepository, org input.CurrentOrganization, entitlements interfaces.EntitlementsService) *UseCase {
	if repo == nil {
		panic("upsert: mcp server repository is required")
	}
	if org == nil {
		panic("upsert: current organization is required")
	}
	if entitlements == nil {
		panic("upsert: entitlements service is required")
	}
	return &UseCase{repo: repo, org: org, entitlements: entitlements}
}

// WithOAuthProbe enables the post-write discovery probe. The probe needs
// both ports, and probeOAuthDiscovery enforces that: a caller who wires only
// one degrades to the no-I/O behaviour instead of panicking at request time.
func (u *UseCase) WithOAuthProbe(oauth output.MCPOAuthClient, connections output.MCPConnectionStore) *UseCase {
	u.oauth = oauth
	u.connections = connections
	return u
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
