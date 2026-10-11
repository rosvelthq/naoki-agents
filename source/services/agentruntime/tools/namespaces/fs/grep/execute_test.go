package grep

import (
	"context"
	"encoding/json"
	"naokiagents/services/agentruntime/tools/unit"
	"testing"
)

type recorder struct{ argv []string }

func (r *recorder) Exec(_ context.Context, a []string, _ string) (unit.Result, error) {
	r.argv = a
	return unit.Result{Stdout: "a.go:1:match\n"}, nil
}
func TestRunBuildsRipgrep(t *testing.T) {
	r := &recorder{}
	got, err := Run(context.Background(), r, json.RawMessage(`{"pattern":"match","path":"src","include":"*.go"}`))
	if err != nil || got.Content != "a.go:1:match\n" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if r.argv[0] != "rg" || r.argv[len(r.argv)-1] != "/workspace/src" {
		t.Fatalf("argv=%q", r.argv)
	}
}
