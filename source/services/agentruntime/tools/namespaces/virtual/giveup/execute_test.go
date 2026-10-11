package giveup

import (
	"context"
	"encoding/json"
	"naokiagents/services/agentruntime"
	"testing"
)

func TestRunStopsAsGaveUp(t *testing.T) {
	got, err := Run(context.Background(), nil, json.RawMessage(`{"reason":"blocked"}`))
	if err != nil || !got.Abort || got.Stop != agentruntime.StopGaveUp || got.Content != "blocked" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}
