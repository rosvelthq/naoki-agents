package gitstatus

import (
	"context"
	"naokiagents/services/agentruntime/tools/unit"
	"testing"
)

type recorder struct{ argv []string }

func (r *recorder) Exec(_ context.Context, a []string, _ string) (unit.Result, error) {
	r.argv = a
	return unit.Result{Stdout: " M a.go"}, nil
}
func TestRunUsesPorcelain(t *testing.T) {
	r := &recorder{}
	got, err := Run(context.Background(), r, nil)
	if err != nil || got.Content != " M a.go" || r.argv[4] != "--porcelain" {
		t.Fatalf("got=%+v argv=%q err=%v", got, r.argv, err)
	}
}
