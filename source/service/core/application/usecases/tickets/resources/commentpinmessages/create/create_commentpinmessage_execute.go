package create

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
	if cmd.Text == "" {
		return Response{}, fmt.Errorf("%w", commentpin.ErrTextRequired)
	}

	pin, err := u.tickets.GetCommentPinByID(ctx, cmd.PinID)
	if err != nil {
		return Response{}, fmt.Errorf("get comment pin: %w", err)
	}
	if pin == nil {
		return Response{}, fmt.Errorf("%w", commentpin.ErrPinNotFound)
	}

	msg := commentpin.Message{PinID: cmd.PinID, Text: cmd.Text}
	if cmd.AccountID != "" {
		msg.CreatedBy = &cmd.AccountID
	}

	id, _, err := u.tickets.CreateCommentPinMessage(ctx, msg)
	if err != nil {
		return Response{}, fmt.Errorf("create comment pin message: %w", err)
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.CommentPinUpsert{TicketID: pin.TicketID, PinID: pin.ID})

	return Response{ID: id}, nil
}
