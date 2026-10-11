package findfiles

import (
	"context"
	"encoding/json"
	"naokiagents/services/agentruntime/tools/unit"
	"testing"
)

type recorder struct{ argv []string }

func (r *recorder) Exec(_ context.Context, a []string, _ string) (unit.Result, error) {
	r.argv = a
	return unit.Result{Stdout: "/workspace/a.go\n"}, nil
}
func TestRunConfinesAndBuildsFind(t *testing.T) {
	r := &recorder{}
	got, err := Run(context.Background(), r, json.RawMessage(`{"pattern":"*.go","path":"."}`))
	if err != nil || got.Content != "/workspace/a.go" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if len(r.argv) < 2 || r.argv[0] != "find" || r.argv[1] != "/workspace" {
		t.Fatalf("argv=%q", r.argv)
	}
}
