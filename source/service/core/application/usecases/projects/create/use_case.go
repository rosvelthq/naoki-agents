package create

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
	trackers output.TicketTrackerRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	trackers output.TicketTrackerRepository,
) *UseCase {
	return &UseCase{projects: projects, trackers: trackers}
}

func (h *UseCase) Execute(ctx context.Context, cmd Command) (*Response, error) {
	p := project.Project{
		Name:           cmd.Name,
		BaseBranch:     cmd.BaseBranch,
		OrganizationID: cmd.OrganizationID,
	}

	if _, err := h.projects.Create(ctx, p); err != nil {
		return nil, fmt.Errorf("create project: %w", err)
	}

	tracker := tickettracker.TicketTracker{
		OrganizationID: cmd.OrganizationID,
		Name:           cmd.Name + " Tickets",
		Alias:          cmd.Name,
		Integration:    tickettracker.IntegrationInternal,
	}
	if _, err := h.trackers.Create(ctx, tracker); err != nil {
		return nil, fmt.Errorf("create ticket tracker: %w", err)
	}

	return &Response{
		Name:         p.Name,
		BaseBranch:   p.BaseBranch,
		TrackerAlias: tracker.Alias,
	}, nil
}
