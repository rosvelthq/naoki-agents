package link

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/supabaseintegration"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" || cmd.AccountID == "" || cmd.ConnectionID == "" || cmd.RemoteProjectID == "" {
		return Response{}, errors.New("organization, project, account, connection, and remote project are required")
	}
	resource := integration.Resource{OrganizationID: cmd.OrganizationID, ProjectID: cmd.ProjectID, Provider: integration.ProviderSupabase, Slug: cmd.Slug, Enabled: true, CreatedByAccountID: cmd.AccountID}
	if err := resource.Validate(); err != nil {
		return Response{}, err
	}
	organizations, projects, err := u.service.Discover(ctx, cmd.OrganizationID, cmd.ConnectionID)
	if err != nil {
		return Response{}, err
	}
	var selected *supabaseintegration.RemoteProject
	for i := range projects {
		if projects[i].Ref == cmd.RemoteProjectID || projects[i].ID == cmd.RemoteProjectID {
			selected = &projects[i]
			break
		}
	}
	if selected == nil {
		return Response{}, fmt.Errorf("Supabase project %q is not available through this connection", cmd.RemoteProjectID)
	}
	orgName := ""
	for _, org := range organizations {
		if org.ID == selected.OrganizationID {
			orgName = org.Name
			break
		}
	}
	created, err := u.repository.CreateProjectLink(ctx, resource, supabaseintegration.ProjectLink{ConnectionID: cmd.ConnectionID, RemoteOrganizationID: selected.OrganizationID, RemoteOrganizationName: orgName, RemoteProjectID: selected.Ref, RemoteProjectName: selected.Name})
	if err != nil {
		return Response{}, err
	}
	return Response{Link: created}, nil
}
