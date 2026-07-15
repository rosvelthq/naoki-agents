package list

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	tk, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}
	rows, err := u.overlays.ListByTicket(ctx, tk.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list overlays: %w", err)
	}
	items := make([]OverlayItem, len(rows))
	for i, o := range rows {
		item := OverlayItem{
			RepositoryID: o.RepositoryID,
			Name:         o.Name,
			ValueTarget:  string(o.ValueTarget),
			Sensitive:    o.Sensitive,
			Reference:    o.Reference,
		}
		if !o.Sensitive {
			item.Value = o.Value
		}
		items[i] = item
	}
	return Response{Overlays: items}, nil
}
