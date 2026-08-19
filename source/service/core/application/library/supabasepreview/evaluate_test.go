package supabasepreview_test

import (
	"testing"

	"naokiagents/service/core/application/library/supabasepreview"
	"naokiagents/service/core/domain/supabaseintegration"
)

func TestEvaluate_EmptyIsReady(t *testing.T) {
	ready, pending, err := supabasepreview.Evaluate(nil)
	if err != nil || !ready || len(pending) != 0 {
		t.Fatalf("ready=%v pending=%v err=%v", ready, pending, err)
	}
}

func TestEvaluate_ReadySkipsEnqueue(t *testing.T) {
	ready, pending, err := supabasepreview.Evaluate([]supabaseintegration.Assignment{{ID: "a1", Status: "ready"}})
	if err != nil || !ready || len(pending) != 0 {
		t.Fatalf("ready=%v pending=%v err=%v", ready, pending, err)
	}
}

func TestEvaluate_PendingReturnsIDs(t *testing.T) {
	ready, pending, err := supabasepreview.Evaluate([]supabaseintegration.Assignment{
		{ID: "a1", Status: "pending"},
		{ID: "a2", Status: "ready"},
		{ID: "a3", Status: "failed", LastErrorCode: "provider_error"},
	})
	if err != nil || ready {
		t.Fatalf("ready=%v err=%v", ready, err)
	}
	if len(pending) != 2 || pending[0] != "a1" || pending[1] != "a3" {
		t.Fatalf("pending=%v", pending)
	}
}

func TestEvaluate_NeedsReconnectIsTerminal(t *testing.T) {
	_, _, err := supabasepreview.Evaluate([]supabaseintegration.Assignment{
		{ID: "a1", Status: "failed", LastErrorCode: "needs_reconnect"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
}
