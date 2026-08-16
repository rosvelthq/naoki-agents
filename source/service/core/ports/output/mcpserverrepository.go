package output

import (
	"context"

	"naokiagents/service/core/domain/mcpserver"
)

// MCPServerRepository persists organization-scoped MCP server
// configuration (user intent) and the explicit project links. It accepts
// and returns domain types, never DTOs. List/get expose masked header keys
// only; cleartext lives in headers_cipher until ResolveHeaders.
//
// The repository instance is bound to one organization; methods take no
// organizationID. Server names are unique per organization, so a name
// resolves a single server regardless of project. Visibility to a project
// (is_all_projects OR an explicit link) is enforced by the service, not
// the repository.
//
// The connection/OAuth state of a server lives behind a separate port
// ([MCPConnectionStore]); this repository never touches tokens.
type MCPServerRepository interface {
	// ListAll returns every server in the organization, including
	// disabled ones. Order is unspecified. Backs catalog management.
	ListAll(ctx context.Context) ([]mcpserver.MCPServer, error)

	// ListForProject returns servers visible to a project: those with
	// is_all_projects OR an explicit link in wsp_mcp_server_projects.
	// Includes disabled ones.
	ListForProject(ctx context.Context, projectID string) ([]mcpserver.MCPServer, error)

	// ListOrgScoped returns servers with is_org_scoped set — the set the
	// assistant chat may use with no project context.
	ListOrgScoped(ctx context.Context) ([]mcpserver.MCPServer, error)

	// GetByName returns a single server by name (org-unique), or nil when
	// no such row exists (not an error). Header values are masked (empty
	// strings) — only the keys are returned. Use ResolveHeaders for
	// cleartext at dial time.
	GetByName(ctx context.Context, name string) (*mcpserver.MCPServer, error)

	// ResolveHeaders decrypts and returns the cleartext static headers for
	// a server (key → value). Returns nil when the server has none. This
	// is the only path that exposes header cleartext; keep the result
	// short-lived.
	ResolveHeaders(ctx context.Context, name string) (map[string]string, error)

	// Upsert inserts or updates a server by (organization_id, name).
	// Header values must already be refs; the caller (upsert use case)
	// vaults literals within the same transaction.
	Upsert(ctx context.Context, s mcpserver.MCPServer) error

	// Delete removes a server by name. Idempotent: deleting a missing row
	// is not an error. FK ON DELETE CASCADE removes the matching
	// connection row and any project links.
	Delete(ctx context.Context, name string) error

	// LinkProject creates an explicit server↔project link. Idempotent.
	LinkProject(ctx context.Context, serverID, projectID string) error

	// UnlinkProject removes an explicit server↔project link. Idempotent.
	UnlinkProject(ctx context.Context, serverID, projectID string) error

	// ProjectIDsFor returns the project ids explicitly linked to a server.
	ProjectIDsFor(ctx context.Context, serverID string) ([]string, error)
	CountByOrganization(ctx context.Context, organizationID string) (int64, error)
}
