package create

import (
	"context"
	"fmt"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/tickettracker"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	p := project.Project{
		Name: cmd.Name,
	}

	organizationID := h.org.ID()
	if organizationID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
	}
	if err := h.entitlements.Check(ctx, interfaces.EntitlementCheck{
		OrganizationID: organizationID,
		Feature:        billing.FeatureProjects,
		Requested:      1,
	}); err != nil {
		return Response{}, err
	}

	projectID, err := h.projects.Create(ctx, p)
	if err != nil {
		return Response{}, fmt.Errorf("create project: %w", err)
	}

	tracker := tickettracker.TicketTracker{
		ProjectID:   projectID,
		Name:        cmd.Name + " Tickets",
		Alias:       cmd.Name,
		Integration: tickettracker.IntegrationInternal,
	}
	if _, err := h.trackers.Create(ctx, tracker); err != nil {
		return Response{}, fmt.Errorf("create ticket tracker: %w", err)
	}

	return Response{
		ID:           projectID,
		Name:         p.Name,
		TrackerAlias: tracker.Alias,
	}, nil
}
