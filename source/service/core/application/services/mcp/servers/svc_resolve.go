package servers

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/ports/output"
)

// ListForProject returns enabled servers visible to a project (repo
// applies is_all_projects OR explicit link) with computed status — no
// secrets. Backs mcp_list_servers in the ticket loops.
func (s *Service) ListForProject(ctx context.Context, organizationID, projectID string) ([]interfaces.MCPServerInfo, error) {
	servers, err := s.repo.ListForProject(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("list mcp servers: %w", err)
	}
	return s.toInfos(ctx, organizationID, servers)
}

// ListForOrg returns enabled org-scoped servers (is_org_scoped) with
// computed status. Backs mcp_list_servers in the assistant chat.
func (s *Service) ListForOrg(ctx context.Context, organizationID string) ([]interfaces.MCPServerInfo, error) {
	servers, err := s.repo.ListOrgScoped(ctx)
	if err != nil {
		return nil, fmt.Errorf("list org mcp servers: %w", err)
	}
	return s.toInfos(ctx, organizationID, servers)
}

func (s *Service) toInfos(ctx context.Context, organizationID string, servers []mcpserver.MCPServer) ([]interfaces.MCPServerInfo, error) {
	var out []interfaces.MCPServerInfo
	for _, srv := range servers {
		if !srv.Enabled {
			continue
		}
		facts, err := s.connectionFacts(ctx, organizationID, srv.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, interfaces.MCPServerInfo{
			Name:        srv.Name,
			Description: srv.Description,
			URL:         srv.URL,
			Status:      mcpserver.ComputeStatus(srv, facts),
		})
	}
	return out, nil
}

// EndpointFor resolves ONE enabled server to a dial-ready endpoint at
// call time. Header secrets → cleartext (pgcrypto). A server whose
// computed status is needs_authorization returns
// [interfaces.ErrMCPNeedsAuthorization] so the tool reports it without
// aborting the loop. An empty projectID means org scope (assistant chat).
func (s *Service) EndpointFor(ctx context.Context, organizationID, projectID, server string) (output.MCPServerEndpoint, error) {
	srv, err := s.repo.GetByName(ctx, server)
	if err != nil {
		return output.MCPServerEndpoint{}, fmt.Errorf("get mcp server: %w", err)
	}
	if srv == nil || !srv.Enabled {
		return output.MCPServerEndpoint{}, fmt.Errorf("mcp server %q not found or disabled", server)
	}

	visible, err := s.visibleTo(ctx, *srv, projectID)
	if err != nil {
		return output.MCPServerEndpoint{}, err
	}
	if !visible {
		return output.MCPServerEndpoint{}, fmt.Errorf("mcp server %q not available in this scope", server)
	}

	return s.resolveEndpoint(ctx, organizationID, *srv)
}

// EndpointForCatalog resolves any catalog server without a visibility
// check — admin `inspect` only.
func (s *Service) EndpointForCatalog(ctx context.Context, organizationID, server string) (output.MCPServerEndpoint, error) {
	srv, err := s.repo.GetByName(ctx, server)
	if err != nil {
		return output.MCPServerEndpoint{}, fmt.Errorf("get mcp server: %w", err)
	}
	if srv == nil || !srv.Enabled {
		return output.MCPServerEndpoint{}, fmt.Errorf("mcp server %q not found or disabled", server)
	}
	return s.resolveEndpoint(ctx, organizationID, *srv)
}

func (s *Service) resolveEndpoint(ctx context.Context, organizationID string, srv mcpserver.MCPServer) (output.MCPServerEndpoint, error) {
	facts, err := s.connectionFacts(ctx, organizationID, srv.ID)
	if err != nil {
		return output.MCPServerEndpoint{}, err
	}
	if mcpserver.ComputeStatus(srv, facts) == mcpserver.StatusNeedsAuthorization {
		return output.MCPServerEndpoint{}, fmt.Errorf("%w: %s", interfaces.ErrMCPNeedsAuthorization, srv.Name)
	}

	headers, err := s.repo.ResolveHeaders(ctx, srv.Name)
	if err != nil {
		return output.MCPServerEndpoint{}, fmt.Errorf("resolve mcp headers: %w", err)
	}

	// OAuth owns the Authorization header for connected servers.
	if facts != nil && facts.HasLiveToken {
		token, err := s.accessToken(ctx, organizationID, srv.ID, srv.URL)
		if err != nil {
			return output.MCPServerEndpoint{}, err
		}
		if token != "" {
			if headers == nil {
				headers = map[string]string{}
			}
			headers["Authorization"] = "Bearer " + token
		}
	}

	return output.MCPServerEndpoint{Name: srv.Name, URL: srv.URL, Headers: headers}, nil
}

// visibleTo reports whether a server may be used in the given scope. An
// empty projectID is org scope (chat): requires is_org_scoped. A project
// scope requires is_all_projects OR an explicit link.
func (s *Service) visibleTo(ctx context.Context, srv mcpserver.MCPServer, projectID string) (bool, error) {
	if projectID == "" {
		return srv.IsOrgScoped, nil
	}
	if srv.IsAllProjects {
		return true, nil
	}
	linked, err := s.repo.ProjectIDsFor(ctx, srv.ID)
	if err != nil {
		return false, fmt.Errorf("list mcp server projects: %w", err)
	}
	for _, id := range linked {
		if id == projectID {
			return true, nil
		}
	}
	return false, nil
}

// connectionFacts reads the connection row (if any) into the pure-domain
// projection used by ComputeStatus.
func (s *Service) connectionFacts(ctx context.Context, organizationID, serverID string) (*mcpserver.ConnectionFacts, error) {
	if s.connections == nil {
		return nil, nil
	}
	conn, err := s.connections.Get(ctx, organizationID, serverID)
	if err != nil {
		return nil, fmt.Errorf("get mcp connection: %w", err)
	}
	if conn == nil {
		return nil, nil
	}
	return &mcpserver.ConnectionFacts{
		HasDiscovery: conn.HasDiscovery(),
		HasLiveToken: conn.HasLiveToken,
	}, nil
}
