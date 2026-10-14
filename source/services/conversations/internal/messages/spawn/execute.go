package spawn

import (
	"context"

	"naokiagents/services/conversations"
)

type Port interface {
	AppendSpawned(context.Context, conversations.AppendSpawned) (conversations.Message, error)
}

type UseCase struct{ port Port }

func New(port Port) *UseCase { return &UseCase{port: port} }

func (u *UseCase) Execute(ctx context.Context, c conversations.AppendSpawned) (conversations.Message, error) {
	return u.port.AppendSpawned(ctx, c)
}
