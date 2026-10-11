package gitcommit

import (
	"context"
	"encoding/json"
	"naokiagents/services/agentruntime/tools/unit"
	"testing"
)

type recorder struct {
	argv [][]string
	n    int
}

func (r *recorder) Exec(_ context.Context, a []string, _ string) (unit.Result, error) {
	r.argv = append(r.argv, a)
	r.n++
	if r.n == 3 {
		return unit.Result{Stdout: "abc\n"}, nil
	}
	return unit.Result{}, nil
}
func TestRunStagesCommitsAndReadsHead(t *testing.T) {
	r := &recorder{}
	got, err := Run(context.Background(), r, json.RawMessage(`{"message":"save"}`))
	if err != nil || got.Content == "" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if len(r.argv) != 4 || r.argv[0][3] != "add" || r.argv[1][7] != "commit" {
		t.Fatalf("argv=%q", r.argv)
	}
}
