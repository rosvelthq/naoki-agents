package processlogs

import (
	"context"
	"encoding/json"
	"naokiagents/services/agentruntime/tools/unit"
	"testing"
)

type recorder struct{}

func (recorder) Exec(context.Context, []string, string) (unit.Result, error) {
	return unit.Result{}, nil
}
func TestRunRejectsInvalidProcessID(t *testing.T) {
	got, err := Run(context.Background(), recorder{}, json.RawMessage(`{"id":"../bad"}`))
	if err != nil || got.Content == "" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}
