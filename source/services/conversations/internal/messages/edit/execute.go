package edit

import (
	"context"
	"naokiagents/services/conversations"
)

type Port interface {
	Edit(context.Context, conversations.EditUserMessage) (conversations.Message, bool, error)
	Delete(context.Context, conversations.DeleteUserMessage) (bool, error)
}
type UseCase struct{ port Port }

func New(p Port) *UseCase { return &UseCase{port: p} }
func (u *UseCase) Edit(ctx context.Context, c conversations.EditUserMessage) (conversations.Message, error) {
	m, editable, err := u.port.Edit(ctx, c)
	if err != nil {
		return conversations.Message{}, err
	}
	if !editable {
		return conversations.Message{}, conversations.ErrNotEditable
	}
	return m, nil
}
func (u *UseCase) Delete(ctx context.Context, c conversations.DeleteUserMessage) error {
	editable, err := u.port.Delete(ctx, c)
	if err != nil {
		return err
	}
	if !editable {
		return conversations.ErrNotEditable
	}
	return nil
}
