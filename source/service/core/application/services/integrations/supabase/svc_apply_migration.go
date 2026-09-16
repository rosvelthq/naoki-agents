package supabase

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/supabaseintegration"
)

// ApplyMigration applies one SQL migration to the linked Supabase project
// (RemoteProjectID), not a ticket preview branch. No CreateBranch.
func (s *service) ApplyMigration(ctx context.Context, organizationID, projectID, resourceID, name, query string) error {
	organizationID = strings.TrimSpace(organizationID)
	projectID = strings.TrimSpace(projectID)
	resourceID = strings.TrimSpace(resourceID)
	query = strings.TrimSpace(query)
	if organizationID == "" || projectID == "" || resourceID == "" || query == "" {
		return fmt.Errorf("supabase ApplyMigration: organization, project, resource, and query are required")
	}
	link, err := s.repository.GetProjectLink(ctx, organizationID, projectID, resourceID)
	if err != nil {
		return err
	}
	if link == nil {
		return fmt.Errorf("supabase ApplyMigration: project link missing")
	}
	ref := strings.TrimSpace(link.RemoteProjectID)
	if ref == "" {
		return fmt.Errorf("supabase ApplyMigration: remote project ref missing")
	}
	token, err := s.accessToken(ctx, organizationID, link.ConnectionID)
	if err != nil {
		return err
	}
	migName := strings.TrimSuffix(strings.TrimSpace(name), ".sql")
	if err := s.client.ApplyMigration(ctx, token, ref, migName, query); err != nil {
		return fmt.Errorf("apply migration %s on %s: %w", migName, ref, err)
	}
	return nil
}

// ListAppliedMigrations returns migration history already on the linked project.
func (s *service) ListAppliedMigrations(ctx context.Context, organizationID, projectID, resourceID string) ([]supabaseintegration.AppliedMigration, error) {
	organizationID = strings.TrimSpace(organizationID)
	projectID = strings.TrimSpace(projectID)
	resourceID = strings.TrimSpace(resourceID)
	if organizationID == "" || projectID == "" || resourceID == "" {
		return nil, fmt.Errorf("supabase ListAppliedMigrations: organization, project, and resource are required")
	}
	link, err := s.repository.GetProjectLink(ctx, organizationID, projectID, resourceID)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, fmt.Errorf("supabase ListAppliedMigrations: project link missing")
	}
	ref := strings.TrimSpace(link.RemoteProjectID)
	if ref == "" {
		return nil, fmt.Errorf("supabase ListAppliedMigrations: remote project ref missing")
	}
	token, err := s.accessToken(ctx, organizationID, link.ConnectionID)
	if err != nil {
		return nil, err
	}
	out, err := s.client.ListMigrations(ctx, token, ref)
	if err != nil {
		return nil, fmt.Errorf("list migrations on %s: %w", ref, err)
	}
	return out, nil
}

// ListProjectLinks returns Supabase project links for a Naoki project.
func (s *service) ListProjectLinks(ctx context.Context, organizationID, projectID string) ([]supabaseintegration.ProjectLink, error) {
	return s.repository.ListProjectLinks(ctx, organizationID, projectID)
}

// PingConnection verifies the OAuth token for a connection can call the Management API.
func (s *service) PingConnection(ctx context.Context, organizationID, connectionID string) error {
	token, err := s.accessToken(ctx, organizationID, connectionID)
	if err != nil {
		return err
	}
	_, err = s.client.ListProjects(ctx, token)
	return err
}
