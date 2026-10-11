package gitdiff

import (
	"context"
	"encoding/json"
	"naokiagents/services/agentruntime/tools/unit"
	"testing"
)

type recorder struct{ argv []string }

func (r *recorder) Exec(_ context.Context, a []string, _ string) (unit.Result, error) {
	r.argv = a
	return unit.Result{Stdout: "diff"}, nil
}
func TestRunUsesRequestedRef(t *testing.T) {
	r := &recorder{}
	got, err := Run(context.Background(), r, json.RawMessage(`{"ref":"HEAD~1"}`))
	if err != nil || got.Content != "diff" || r.argv[len(r.argv)-1] != "HEAD~1" {
		t.Fatalf("got=%+v argv=%q err=%v", got, r.argv, err)
	}
}
