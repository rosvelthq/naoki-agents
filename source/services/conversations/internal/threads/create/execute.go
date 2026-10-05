package create

import (
	"context"
	"naokiagents/services/conversations"
)

type Port interface {
	Create(context.Context, conversations.CreateThread) (conversations.Thread, error)
}
type UseCase struct{ port Port }

func New(p Port) *UseCase { return &UseCase{port: p} }
func (u *UseCase) Execute(ctx context.Context, cmd conversations.CreateThread) (conversations.Thread, error) {
	return u.port.Create(ctx, cmd)
}
