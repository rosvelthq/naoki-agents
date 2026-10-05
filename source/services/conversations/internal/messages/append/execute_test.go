package append

import (
	"context"
	"naokiagents/services/conversations"
	"testing"
)

type fake struct{ rows []conversations.NewMessage }

func (f *fake) AppendAtomic(_ context.Context, _, _ string, _ bool, rows []conversations.NewMessage) ([]conversations.Message, error) {
	f.rows = rows
	return nil, nil
}
func TestExecutePreservesCommandOrder(t *testing.T) {
	f := &fake{}
	_, err := New(f).Execute(context.Background(), conversations.Append{Messages: []conversations.NewMessage{{ID: "first"}, {ID: "second"}}})
	if err != nil || len(f.rows) != 2 || f.rows[0].ID != "first" || f.rows[1].ID != "second" {
		t.Fatalf("rows %+v: %v", f.rows, err)
	}
}
