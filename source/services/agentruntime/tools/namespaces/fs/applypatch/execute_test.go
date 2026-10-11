package applypatch

import (
	"context"
	"encoding/json"
	"naokiagents/services/agentruntime/tools/unit"
	"testing"
)

type recorder struct{ argv [][]string }

func (r *recorder) Exec(_ context.Context, a []string, _ string) (unit.Result, error) {
	r.argv = append(r.argv, a)
	return unit.Result{}, nil
}
func TestRunBuildsGitApply(t *testing.T) {
	r := &recorder{}
	got, err := Run(context.Background(), r, json.RawMessage(`{"diff":"+++ b/a.txt\n"}`))
	if err != nil || got.Content != "{\"files_changed\":1}" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if len(r.argv) != 2 || r.argv[1][0] != "git" {
		t.Fatalf("argv=%q", r.argv)
	}
}
