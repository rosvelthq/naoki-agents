package readfile

import (
	"context"
	"encoding/json"
	"naokiagents/services/agentruntime/tools/unit"
	"testing"
)

type recorder struct{ argv [][]string }

func (r *recorder) Exec(_ context.Context, a []string, _ string) (unit.Result, error) {
	r.argv = append(r.argv, a)
	if a[0] == "wc" {
		return unit.Result{Stdout: "5 /workspace/a.txt\n"}, nil
	}
	return unit.Result{Stdout: "hello"}, nil
}
func TestRunChecksSizeThenReads(t *testing.T) {
	r := &recorder{}
	got, err := Run(context.Background(), r, json.RawMessage(`{"path":"a.txt"}`))
	if err != nil || got.Content != "hello" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if len(r.argv) != 2 || r.argv[1][0] != "cat" {
		t.Fatalf("argv=%q", r.argv)
	}
}
