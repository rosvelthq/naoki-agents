package link

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Name == "" {
		return Response{}, fmt.Errorf("mcp server name is required")
	}

	p, err := u.projects.GetByID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("project %q not found", cmd.ProjectID)
	}

	srv, err := u.repo.GetByName(ctx, cmd.Name)
	if err != nil {
		return Response{}, fmt.Errorf("get mcp server: %w", err)
	}
	if srv == nil {
		return Response{}, fmt.Errorf("mcp server %q not found", cmd.Name)
	}

	if err := u.repo.LinkProject(ctx, srv.ID, p.ID); err != nil {
		return Response{}, fmt.Errorf("link mcp server: %w", err)
	}
	return Response{}, nil
}
