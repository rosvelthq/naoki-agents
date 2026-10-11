package listdir

import (
	"context"
	"encoding/json"
	"naokiagents/services/agentruntime/tools/unit"
	"strings"
	"testing"
)

type recorder struct{ argv []string }

func (r *recorder) Exec(_ context.Context, a []string, _ string) (unit.Result, error) {
	r.argv = a
	return unit.Result{}, nil
}
func TestRunRejectsPathOutsideWorkspace(t *testing.T) {
	got, err := Run(context.Background(), &recorder{}, json.RawMessage(`{"path":"../secret"}`))
	if err != nil || !strings.Contains(got.Content, "outside /workspace") {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}
