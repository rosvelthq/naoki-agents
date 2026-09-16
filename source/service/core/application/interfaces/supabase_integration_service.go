package interfaces

import (
	"context"

	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/supabaseintegration"
)

type SupabaseResolvedOutput struct {
	Value     string
	Sensitive bool
	Warning   string
}

type SupabaseIntegrationService interface {
	Discover(ctx context.Context, organizationID, connectionID string) ([]supabaseintegration.RemoteOrganization, []supabaseintegration.RemoteProject, error)
	EnsureTicketAssignments(ctx context.Context, organizationID, projectID, ticketID string) ([]supabaseintegration.Assignment, error)
	ProvisionAssignment(ctx context.Context, organizationID, assignmentID string) error
	ResolveOutput(ctx context.Context, organizationID, projectID, ticketID string, ref integration.Reference) (SupabaseResolvedOutput, error)
	ListProjectLinks(ctx context.Context, organizationID, projectID string) ([]supabaseintegration.ProjectLink, error)
	PingConnection(ctx context.Context, organizationID, connectionID string) error
	// ApplyMigration applies SQL to the linked remote project (not a preview branch).
	ApplyMigration(ctx context.Context, organizationID, projectID, resourceID, name, query string) error
	// ListAppliedMigrations returns migration history already on the linked project.
	ListAppliedMigrations(ctx context.Context, organizationID, projectID, resourceID string) ([]supabaseintegration.AppliedMigration, error)
}
