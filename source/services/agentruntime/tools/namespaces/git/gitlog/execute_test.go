package gitlog

import (
	"context"
	"encoding/json"
	"naokiagents/services/agentruntime/tools/unit"
	"testing"
)

type recorder struct{ argv []string }

func (r *recorder) Exec(_ context.Context, a []string, _ string) (unit.Result, error) {
	r.argv = a
	return unit.Result{Stdout: "abc"}, nil
}
func TestRunCapsAndScopesLog(t *testing.T) {
	r := &recorder{}
	got, err := Run(context.Background(), r, json.RawMessage(`{"count":999,"oneline":true,"file_path":"a.go"}`))
	if err != nil || got.Content != "abc" || r.argv[len(r.argv)-1] != "/workspace/a.go" {
		t.Fatalf("got=%+v argv=%q err=%v", got, r.argv, err)
	}
}
