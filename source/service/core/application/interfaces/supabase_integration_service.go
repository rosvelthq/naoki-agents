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
}
