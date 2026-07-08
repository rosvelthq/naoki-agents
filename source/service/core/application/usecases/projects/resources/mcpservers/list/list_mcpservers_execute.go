package list

import (
	"context"
	"fmt"
	"sort"

	"naokiagents/service/core/domain/mcpserver"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	servers, err := u.repo.ListAll(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("list mcp servers: %w", err)
	}

	items := make([]ServerItem, len(servers))
	for i, s := range servers {
		projectIDs, err := u.repo.ProjectIDsFor(ctx, s.ID)
		if err != nil {
			return Response{}, fmt.Errorf("list mcp server projects: %w", err)
		}
		facts, err := u.connectionFacts(ctx, cmd.OrganizationID, s.ID)
		if err != nil {
			return Response{}, err
		}
		items[i] = ServerItem{
			Name:          s.Name,
			URL:           s.URL,
			Description:   s.Description,
			Enabled:       s.Enabled,
			IsOrgScoped:   s.IsOrgScoped,
			IsAllProjects: s.IsAllProjects,
			Headers:       s.Headers,
			ProjectIDs:    projectIDs,
			Status:        mcpserver.ComputeStatus(s, facts),
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })

	return Response{Servers: items}, nil
}

func (u *UseCase) connectionFacts(ctx context.Context, organizationID, serverID string) (*mcpserver.ConnectionFacts, error) {
	if u.connections == nil {
		return nil, nil
	}
	conn, err := u.connections.Get(ctx, organizationID, serverID)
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
