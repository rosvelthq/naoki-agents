package redact

import (
	"context"
	"naokiagents/services/conversations"
	"testing"
)

type fake struct{ count int }

func (f *fake) Redact(context.Context, conversations.Redact) (int, error) { return f.count, nil }
func TestReturnsAffectedRows(t *testing.T) {
	got, err := New(&fake{count: 3}).Execute(context.Background(), conversations.Redact{})
	if err != nil || got != 3 {
		t.Fatalf("%d %v", got, err)
	}
}
