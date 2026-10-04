package fork

import (
	"context"
	"naokiagents/services/conversations"
)

type Port interface {
	Fork(context.Context, conversations.ForkThread) (conversations.Thread, error)
}
type UseCase struct{ port Port }

func New(p Port) *UseCase { return &UseCase{port: p} }
func (u *UseCase) Execute(ctx context.Context, c conversations.ForkThread) (conversations.Thread, error) {
	return u.port.Fork(ctx, c)
}
