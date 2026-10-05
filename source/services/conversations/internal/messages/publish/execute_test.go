package publish

import (
	"context"
	"naokiagents/services/conversations"
	"testing"
)

type fake struct{ ids []string }

func (f *fake) PublishAtomic(_ context.Context, _, _ string, ids []string) ([]conversations.Message, error) {
	f.ids = ids
	return nil, nil
}
func TestExecutePreservesIDOrder(t *testing.T) {
	f := &fake{}
	_, _ = New(f).Execute(context.Background(), conversations.Publish{MessageIDs: []string{"b", "a"}})
	if len(f.ids) != 2 || f.ids[0] != "b" {
		t.Fatalf("ids %v", f.ids)
	}
}
