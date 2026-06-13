package create

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/tickettracker"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	p := project.Project{
		Name:           cmd.Name,
		OrganizationID: cmd.OrganizationID,
	}

	projectID, err := h.projects.Create(ctx, p)
	if err != nil {
		return Response{}, fmt.Errorf("create project: %w", err)
	}

	tracker := tickettracker.TicketTracker{
		ProjectID:      projectID,
		OrganizationID: cmd.OrganizationID,
		Name:           cmd.Name + " Tickets",
		Alias:          cmd.Name,
		Integration:    tickettracker.IntegrationInternal,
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
