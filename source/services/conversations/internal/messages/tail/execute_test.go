package tail

import (
	"context"
	"naokiagents/services/conversations"
	"testing"
)

func i64(v int64) *int64 { return &v }

type fake struct{}

func (f *fake) Window(context.Context, conversations.Tail) ([]conversations.Message, error) {
	return []conversations.Message{{Position: i64(4)}, {Position: i64(3)}}, nil
}
func TestExecuteReturnsWindowAscending(t *testing.T) {
	f := &fake{}
	got, err := New(f).Execute(context.Background(), conversations.Tail{})
	if err != nil || len(got) != 2 || *got[0].Position != 3 || *got[1].Position != 4 {
		t.Fatalf("got %+v err=%v", got, err)
	}
}
