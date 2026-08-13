package supabase

import (
	"context"

	"naokiagents/service/core/domain/supabaseintegration"
)

func (s *service) EnsureTicketAssignments(ctx context.Context, organizationID, projectID, ticketID string) ([]supabaseintegration.Assignment, error) {
	return s.repository.EnsureTicketAssignments(ctx, organizationID, projectID, ticketID)
}
