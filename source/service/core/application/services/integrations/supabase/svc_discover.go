package supabase

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/supabaseintegration"
)

func (s *service) Discover(ctx context.Context, organizationID, connectionID string) ([]supabaseintegration.RemoteOrganization, []supabaseintegration.RemoteProject, error) {
	token, err := s.accessToken(ctx, organizationID, connectionID)
	if err != nil {
		return nil, nil, err
	}
	organizations, err := s.client.ListOrganizations(ctx, token)
	if err != nil {
		return nil, nil, fmt.Errorf("list Supabase organizations: %w", err)
	}
	projects, err := s.client.ListProjects(ctx, token)
	if err != nil {
		return nil, nil, fmt.Errorf("list Supabase projects: %w", err)
	}
	return organizations, projects, nil
}
