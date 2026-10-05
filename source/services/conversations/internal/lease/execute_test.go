package lease

import (
	"context"
	"errors"
	"naokiagents/services/conversations"
	"testing"
)

type fake struct{ err error }

func (f *fake) Acquire(context.Context, conversations.AcquireLease) (conversations.Lease, error) {
	return conversations.Lease{}, f.err
}
func (f *fake) Release(context.Context, conversations.ReleaseLease) error { return f.err }
func (f *fake) Touch(context.Context, conversations.TouchLease) error     { return f.err }
func TestPreservesLeaseSentinels(t *testing.T) {
	u := New(&fake{err: conversations.ErrLeaseBusy})
	if _, err := u.Acquire(context.Background(), conversations.AcquireLease{}); !errors.Is(err, conversations.ErrLeaseBusy) {
		t.Fatalf("%v", err)
	}
	u = New(&fake{err: conversations.ErrLeaseLost})
	if err := u.Release(context.Background(), conversations.ReleaseLease{}); !errors.Is(err, conversations.ErrLeaseLost) {
		t.Fatalf("%v", err)
	}
	if err := u.Touch(context.Background(), conversations.TouchLease{}); !errors.Is(err, conversations.ErrLeaseLost) {
		t.Fatalf("touch: %v", err)
	}
}
