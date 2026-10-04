package lease

import (
	"context"
	"naokiagents/services/conversations"
)

type Port interface {
	Acquire(context.Context, conversations.AcquireLease) (conversations.Lease, error)
	Release(context.Context, conversations.ReleaseLease) error
	Touch(context.Context, conversations.TouchLease) error
}
type UseCase struct{ port Port }

func New(p Port) *UseCase { return &UseCase{port: p} }
func (u *UseCase) Acquire(ctx context.Context, c conversations.AcquireLease) (conversations.Lease, error) {
	return u.port.Acquire(ctx, c)
}
func (u *UseCase) Release(ctx context.Context, c conversations.ReleaseLease) error {
	return u.port.Release(ctx, c)
}

// Touch is the heartbeat: it needs only the lease id, so any replica can
// keep a turn's lease alive without remembering who took it.
func (u *UseCase) Touch(ctx context.Context, c conversations.TouchLease) error {
	return u.port.Touch(ctx, c)
}
