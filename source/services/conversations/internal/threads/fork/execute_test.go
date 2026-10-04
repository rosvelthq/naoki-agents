package fork

import (
	"context"
	"naokiagents/services/conversations"
	"testing"
)

type fake struct{ at int64 }

func (f *fake) Fork(_ context.Context, c conversations.ForkThread) (conversations.Thread, error) {
	f.at = c.AtPosition
	return conversations.Thread{ForkedAtPosition: &c.AtPosition}, nil
}
func TestExecuteKeepsForkPosition(t *testing.T) {
	f := &fake{}
	got, err := New(f).Execute(context.Background(), conversations.ForkThread{AtPosition: 42})
	if err != nil || f.at != 42 || *got.ForkedAtPosition != 42 {
		t.Fatalf("got %+v %v", got, err)
	}
}
