package upsert

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/variable"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if !variable.ValidName(cmd.Name) {
		return Response{}, fmt.Errorf("invalid variable name: %q", cmd.Name)
	}
	if cmd.Value == "" {
		return Response{}, fmt.Errorf("value is required")
	}
	target, err := variable.ParseValueTarget(cmd.ValueTarget)
	if err != nil {
		return Response{}, err
	}

	tk, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}
	tr, err := u.trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tr == nil {
		return Response{}, fmt.Errorf("tracker not found: %s", tk.TicketTrackerID)
	}
	ok, err := u.links.ExistsByProjectAndRepository(ctx, tr.ProjectID, cmd.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("check repository link: %w", err)
	}
	if !ok {
		return Response{}, fmt.Errorf("%w: repository %s project %s", variable.ErrRepositoryNotLinked, cmd.RepositoryID, tr.ProjectID)
	}

	o := variable.Overlay{
		TicketID:     tk.ID,
		RepositoryID: cmd.RepositoryID,
		Name:         cmd.Name,
		ValueTarget:  target,
		Sensitive:    cmd.Sensitive,
		Value:        cmd.Value,
	}
	if err := u.overlays.Upsert(ctx, o); err != nil {
		return Response{}, fmt.Errorf("upsert overlay: %w", err)
	}
	resp := Response{
		RepositoryID: cmd.RepositoryID,
		Name:         cmd.Name,
		ValueTarget:  string(target),
		Sensitive:    cmd.Sensitive,
	}
	if !cmd.Sensitive {
		resp.Value = cmd.Value
	}
	return resp, nil
}
