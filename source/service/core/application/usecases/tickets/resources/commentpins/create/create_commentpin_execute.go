package create

import (
	"context"
	"fmt"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/domain/commentpin"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.TicketID == "" {
		return Response{}, fmt.Errorf("%w", commentpin.ErrTicketIDRequired)
	}
	if cmd.Route == "" {
		return Response{}, fmt.Errorf("%w", commentpin.ErrRouteRequired)
	}
	if cmd.Selector == "" {
		return Response{}, fmt.Errorf("%w", commentpin.ErrSelectorRequired)
	}
	if cmd.FirstMessage == "" {
		return Response{}, fmt.Errorf("%w", commentpin.ErrTextRequired)
	}
	if err := cmd.Context.Validate(); err != nil {
		return Response{}, err
	}

	pin := commentpin.Pin{
		TicketID: cmd.TicketID,
		Route:    cmd.Route,
		Endpoint: cmd.Endpoint,
		Context:  cmd.Context,
		Selector: cmd.Selector,
		Label:    cmd.Label,
		AnchorX:  cmd.AnchorX,
		AnchorY:  cmd.AnchorY,
		PageX:    cmd.PageX,
		PageY:    cmd.PageY,
		Messages: []commentpin.Message{{Text: cmd.FirstMessage, CreatedBy: accountRef(cmd.AccountID)}},
	}
	pin.CreatedBy = accountRef(cmd.AccountID)

	id, _, err := u.tickets.CreateCommentPin(ctx, pin)
	if err != nil {
		return Response{}, fmt.Errorf("create comment pin: %w", err)
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.CommentPinUpsert{TicketID: cmd.TicketID, PinID: id})

	return Response{ID: id}, nil
}

func accountRef(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}
