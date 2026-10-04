package redact

import (
	"context"
	"naokiagents/services/conversations"
)

type Port interface {
	Redact(context.Context, conversations.Redact) (int, error)
}
type UseCase struct{ port Port }

func New(p Port) *UseCase { return &UseCase{port: p} }
func (u *UseCase) Execute(ctx context.Context, c conversations.Redact) (int, error) {
	return u.port.Redact(ctx, c)
}
