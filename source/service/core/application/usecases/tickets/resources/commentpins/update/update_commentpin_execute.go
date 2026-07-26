package update

import (
	"context"
	"fmt"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/domain/commentpin"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.PinID == "" {
		return Response{}, fmt.Errorf("%w", commentpin.ErrPinIDRequired)
	}

	pin, err := u.tickets.GetCommentPinByID(ctx, cmd.PinID)
	if err != nil {
		return Response{}, fmt.Errorf("get comment pin: %w", err)
	}
	if pin == nil {
		return Response{}, fmt.Errorf("%w", commentpin.ErrPinNotFound)
	}

	if err := u.tickets.SetCommentPinResolved(ctx, cmd.PinID, cmd.Resolved); err != nil {
		return Response{}, fmt.Errorf("set comment pin resolved: %w", err)
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.CommentPinUpsert{TicketID: pin.TicketID, PinID: pin.ID})

	return Response{}, nil
}
