package append

import (
	"context"
	"naokiagents/services/conversations"
)

type Port interface {
	AppendAtomic(context.Context, string, string, bool, []conversations.NewMessage) ([]conversations.Message, error)
}
type UseCase struct{ port Port }

func New(p Port) *UseCase { return &UseCase{port: p} }
func (u *UseCase) Execute(ctx context.Context, c conversations.Append) ([]conversations.Message, error) {
	rows := append([]conversations.NewMessage(nil), c.Messages...)
	return u.port.AppendAtomic(ctx, c.OrganizationID, c.ThreadID, c.Queue, rows)
}
