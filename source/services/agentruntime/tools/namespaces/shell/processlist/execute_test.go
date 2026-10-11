package processlist

import (
	"context"
	"naokiagents/services/agentruntime/tools/unit"
	"testing"
)

type recorder struct{ argv []string }

func (r *recorder) Exec(_ context.Context, a []string, _ string) (unit.Result, error) {
	r.argv = a
	return unit.Result{}, nil
}
func TestRunListsManagedProcesses(t *testing.T) {
	got, err := Run(context.Background(), &recorder{}, nil)
	if err != nil || got.Content == "" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}
