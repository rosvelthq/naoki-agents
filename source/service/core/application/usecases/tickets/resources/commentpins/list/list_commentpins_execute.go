package list

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/commentpin"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.TicketID == "" {
		return Response{}, fmt.Errorf("%w", commentpin.ErrTicketIDRequired)
	}

	pins, total, err := u.tickets.ListCommentPins(ctx, cmd.TicketID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list comment pins: %w", err)
	}

	items := make([]PinItem, len(pins))
	for i, p := range pins {
		item := PinItem{
			ID:        p.ID,
			TicketID:  p.TicketID,
			Route:     p.Route,
			Endpoint:  p.Endpoint,
			Context:   p.Context,
			Selector:  p.Selector,
			Label:     p.Label,
			AnchorX:   p.AnchorX,
			AnchorY:   p.AnchorY,
			PageX:     p.PageX,
			PageY:     p.PageY,
			Resolved:  p.Resolved,
			CreatedBy: p.CreatedBy,
			CreatedAt: p.CreatedAt,
		}
		for _, m := range p.Messages {
			item.Messages = append(item.Messages, MessageItem{
				ID:        m.ID,
				Text:      m.Text,
				CreatedBy: m.CreatedBy,
				CreatedAt: m.CreatedAt,
			})
		}
		items[i] = item
	}

	return Response{Items: items, Total: total}, nil
}
