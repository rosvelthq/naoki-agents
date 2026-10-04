package publish

import (
	"context"
	"naokiagents/services/conversations"
)

type Port interface {
	PublishAtomic(context.Context, string, string, []string) ([]conversations.Message, error)
}
type UseCase struct{ port Port }

func New(p Port) *UseCase { return &UseCase{port: p} }
func (u *UseCase) Execute(ctx context.Context, c conversations.Publish) ([]conversations.Message, error) {
	ids := append([]string(nil), c.MessageIDs...)
	return u.port.PublishAtomic(ctx, c.OrganizationID, c.ThreadID, ids)
}
