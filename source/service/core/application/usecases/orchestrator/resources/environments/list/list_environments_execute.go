package list

import (
	"context"
	"fmt"

	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	rows, total, err := u.environments.List(ctx, output.EnvironmentListFilter{
		TicketID: cmd.TicketID, ProjectID: cmd.ProjectID,
		Offset: cmd.Offset, Limit: cmd.Limit,
	})
	if err != nil {
		return Response{}, fmt.Errorf("list environments: %w", err)
	}
	items := make([]EnvironmentItem, len(rows))
	for i, p := range rows {
		endpoints, err := u.environments.ListEndpointsByEnvironmentID(ctx, p.ID)
		if err != nil {
			return Response{}, fmt.Errorf("list endpoints for %s: %w", p.ID, err)
		}
		views := envshared.BuildEndpointViews(p.ID, endpoints, u.cfg.EnvironmentDomain, u.cfg.PublicBaseURL)
		items[i] = EnvironmentItem{
			ID: p.ID, TicketID: p.TicketID, ProjectID: p.ProjectID,
			Status:    string(p.Status),
			AppStatus: string(p.AppStatus),
			AppError:  p.AppError,
			Phase:     string(p.Phase),
			URL:       envshared.EntryURL(p.ID, endpoints, u.cfg.EnvironmentDomain, u.cfg.PublicBaseURL),
			Endpoints: views,
			ExpiresAt: p.ExpiresAt, CreatedAt: p.CreatedAt,
			LastError: p.LastError,
		}
	}
	return Response{Items: items, Total: total}, nil
}
