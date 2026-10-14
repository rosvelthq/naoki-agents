package get

import (
	"context"
	"fmt"

	envshared "naokiagents/service/core/application/library/environments"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.EnvironmentID == "" {
		return Response{}, fmt.Errorf("get_environment: id is required")
	}
	p, err := u.environments.GetByID(ctx, cmd.EnvironmentID)
	if err != nil {
		return Response{}, fmt.Errorf("get environment: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("environment not found: %s", cmd.EnvironmentID)
	}
	endpoints, err := u.environments.ListEndpointsByEnvironmentID(ctx, p.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list endpoints: %w", err)
	}
	views := envshared.BuildEndpointViews(p.ID, endpoints, u.cfg.EnvironmentDomain, u.cfg.PublicBaseURL)
	return Response{
		ID:        p.ID,
		TicketID:  p.TicketID,
		ProjectID: p.ProjectID,
		Status:    string(p.Status),
		AppStatus: string(p.AppStatus),
		AppError:  p.AppError,
		Phase:     string(p.Phase),
		URL:       envshared.EntryURL(p.ID, endpoints, u.cfg.EnvironmentDomain, u.cfg.PublicBaseURL),
		Endpoints: views,
		LastError: p.LastError,
		ExpiresAt: p.ExpiresAt,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}, nil
}
