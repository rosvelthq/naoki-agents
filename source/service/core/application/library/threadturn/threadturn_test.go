package threadturn_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/threadturn"
	"naokiagents/services/conversations"
)

func TestStatus(t *testing.T) {
	for _, tt := range []struct {
		reason string
		failed bool
		want   conversations.TurnStatus
	}{
		{"DONE", false, conversations.TurnCompleted},
		{"BUDGET_ITERATIONS", false, conversations.TurnCompleted},
		{"INTERRUPTED", false, conversations.TurnInterrupted},
		{"PROVIDER_ERROR", false, conversations.TurnFailed},
		{"DONE", true, conversations.TurnFailed},
	} {
		if got := threadturn.Status(tt.reason, tt.failed); got != tt.want {
			t.Errorf("Status(%q, %v) = %q, want %q", tt.reason, tt.failed, got, tt.want)
		}
	}
}

// appendRecorder implements only Append; any other call panics on the nil
// embedded interface.
type appendRecorder struct {
	interfaces.ConversationHistory
	appended []conversations.Append
}

func (r *appendRecorder) Append(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
	r.appended = append(r.appended, cmd)
	return []conversations.Message{{ID: "ev"}}, nil
}

func (r *appendRecorder) view(t *testing.T) conversations.EventView {
	t.Helper()
	if len(r.appended) != 1 || len(r.appended[0].Messages) != 1 {
		t.Fatalf("appended = %+v", r.appended)
	}
	m := r.appended[0].Messages[0]
	if err := m.Validate(); err != nil {
		t.Fatalf("turn_ended row must validate: %v", err)
	}
	var v conversations.EventView
	if err := m.Payload.DecodeView(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestEndAtRecordsHead(t *testing.T) {
	const sha = "902c910bfeb553777a4a98bb19ac7368c323de65"
	marker := threadturn.Marker{ID: "turn-1", Position: 3}

	rec := &appendRecorder{}
	if _, err := threadturn.EndAt(context.Background(), rec, "org", "thr", marker, conversations.TurnCompleted, "DONE",
		threadturn.Head{SHA: sha, Branch: "naoki/exec/t1/1"}); err != nil {
		t.Fatal(err)
	}
	if v := rec.view(t); v.Kind != conversations.EventTurnEnded || v.HeadSHA != sha || v.Branch != "naoki/exec/t1/1" {
		t.Fatalf("view = %+v", v)
	}

	// No sha: no point to restore, so the branch is dropped too.
	rec = &appendRecorder{}
	if _, err := threadturn.EndAt(context.Background(), rec, "org", "thr", marker, conversations.TurnCompleted, "DONE",
		threadturn.Head{Branch: "naoki/exec/t1/1"}); err != nil {
		t.Fatal(err)
	}
	if v := rec.view(t); v.HeadSHA != "" || v.Branch != "" {
		t.Fatalf("view = %+v", v)
	}

	rec = &appendRecorder{}
	if _, err := threadturn.End(context.Background(), rec, "org", "thr", marker, conversations.TurnFailed, "PROVIDER_ERROR"); err != nil {
		t.Fatal(err)
	}
	if v := rec.view(t); v.HeadSHA != "" || v.Status != conversations.TurnFailed {
		t.Fatalf("view = %+v", v)
	}
}
