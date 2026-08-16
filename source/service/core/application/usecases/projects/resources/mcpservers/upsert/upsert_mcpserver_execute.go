package upsert

import (
	"context"
	"fmt"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/mcpserver"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	// OrganizationID is materialized by the repository from the request
	// scope (CurrentOrganization); the domain aggregate does not carry it
	// through the use case.
	server, err := mcpserver.New("", cmd.Name, cmd.URL, cmd.Description, cmd.Enabled, cmd.IsOrgScoped, cmd.IsAllProjects, cmd.Headers)
	if err != nil {
		return Response{}, err
	}

	existing, err := u.repo.GetByName(ctx, cmd.Name)
	if err != nil {
		return Response{}, err
	}
	if existing == nil {
		organizationID := u.org.ID()
		if organizationID == "" {
			return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
		}
		if err := u.entitlements.Check(ctx, interfaces.EntitlementCheck{
			OrganizationID: organizationID,
			Feature:        billing.FeatureMCPServers,
			Requested:      1,
		}); err != nil {
			return Response{}, err
		}
	}

	if err := u.repo.Upsert(ctx, server); err != nil {
		return Response{}, err
	}

	return Response{
		Name:          server.Name,
		URL:           server.URL,
		Enabled:       server.Enabled,
		IsOrgScoped:   server.IsOrgScoped,
		IsAllProjects: server.IsAllProjects,
	}, nil
}
