package interfaces

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/ports/output"
)

// ErrMCPNeedsAuthorization is returned by EndpointFor when a server has
// OAuth discovery cached but no live token. The meta-tool reports it to
// the LLM ("server requires authorization") instead of aborting the run.
var ErrMCPNeedsAuthorization = errors.New("mcp server requires authorization")

// MCPServerInfo is the non-secret projection of a server for
// mcp_list_servers: identity, description, URL and computed status. No
// headers, no values.
type MCPServerInfo struct {
	Name        string
	Description string
	URL         string
	Status      mcpserver.Status
}

// MCPServersService resolves a project's MCP servers for the ticket agent
// loops. Resolution is lazy and per call: ListForProject is a cheap
// metadata read; EndpointFor resolves ONE server to a ready-to-dial
// endpoint (secret refs → cleartext, OAuth token refreshed) only at the
// moment a tool is invoked. Runs that never touch MCP issue zero queries.
//
// organizationID is threaded from day one for the multiorg refactor.
type MCPServersService interface {
	// ListForProject returns the enabled servers visible to a project
	// (is_all_projects OR explicitly linked) — name, description, URL,
	// computed status, no secrets. Backs mcp_list_servers in ticket loops.
	ListForProject(ctx context.Context, organizationID, projectID string) ([]MCPServerInfo, error)

	// ListForOrg returns the enabled org-scoped servers (is_org_scoped) —
	// the set the assistant chat may use with no project context.
	ListForOrg(ctx context.Context, organizationID string) ([]MCPServerInfo, error)

	// EndpointFor resolves one enabled server to a ready-to-dial endpoint
	// at call time. Header secrets are decrypted; an OAuth server without
	// a live token returns ErrMCPNeedsAuthorization. An empty projectID
	// means org scope (assistant chat): the server must be is_org_scoped;
	// a non-empty projectID requires the server to be visible to it. The
	// returned endpoint's cleartext lives only for the duration of the
	// tool call.
	EndpointFor(ctx context.Context, organizationID, projectID, server string) (output.MCPServerEndpoint, error)

	// EndpointForCatalog resolves any server in the org catalog to a
	// dial-ready endpoint WITHOUT a scope/visibility check. It backs the
	// admin `inspect` capability (catalog management), not agent runs.
	EndpointForCatalog(ctx context.Context, organizationID, server string) (output.MCPServerEndpoint, error)
}
