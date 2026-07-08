package inspect

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/mcpserver"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Name == "" {
		return Response{}, fmt.Errorf("mcp server name is required")
	}

	if u.provider == nil {
		return Response{Reachable: false, Status: string(mcpserver.StatusStatic), Error: "MCP is disabled"}, nil
	}

	// Catalog inspect: resolve without a project/scope check (admin op).
	ep, err := u.servers.EndpointForCatalog(ctx, cmd.OrganizationID, cmd.Name)
	if err != nil {
		if errors.Is(err, interfaces.ErrMCPNeedsAuthorization) {
			return Response{Reachable: false, Status: string(mcpserver.StatusNeedsAuthorization), Error: "server requires authorization"}, nil
		}
		return Response{Reachable: false, Status: string(mcpserver.StatusStatic), Error: err.Error()}, nil
	}

	tools, err := u.provider.ListTools(ctx, ep)
	if err != nil {
		// Live failure is a reported truth, not a use-case error.
		return Response{Reachable: false, Status: string(mcpserver.StatusStatic), Error: err.Error()}, nil
	}

	out := make([]ToolInfo, len(tools))
	for i, t := range tools {
		out[i] = ToolInfo{Name: t.Name, Description: t.Description}
	}
	return Response{Reachable: true, Status: string(mcpserver.StatusStatic), Tools: out}, nil
}
