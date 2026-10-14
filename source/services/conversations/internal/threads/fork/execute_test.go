package fork

import (
	"context"
	"naokiagents/services/conversations"
	"testing"
)

type fake struct {
	at     int64
	target *string
}

func (f *fake) Fork(_ context.Context, c conversations.ForkThread) (conversations.Thread, error) {
	f.at = c.AtPosition
	f.target = c.TargetTicketID
	return conversations.Thread{ForkedAtPosition: &c.AtPosition}, nil
}

func TestExecuteKeepsTargetTicket(t *testing.T) {
	target := "ticket-2"
	f := &fake{}
	if _, err := New(f).Execute(context.Background(), conversations.ForkThread{AtPosition: 2, TargetTicketID: &target}); err != nil {
		t.Fatal(err)
	}
	if f.target == nil || *f.target != target {
		t.Fatalf("target = %v, want %q", f.target, target)
	}
}
func TestExecuteKeepsForkPosition(t *testing.T) {
	f := &fake{}
	got, err := New(f).Execute(context.Background(), conversations.ForkThread{AtPosition: 42})
	if err != nil || f.at != 42 || *got.ForkedAtPosition != 42 {
		t.Fatalf("got %+v %v", got, err)
	}
}
