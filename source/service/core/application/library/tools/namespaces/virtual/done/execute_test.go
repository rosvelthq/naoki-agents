package done_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	donetool "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

func call(summary string) output.LLMToolCall {
	args, _ := json.Marshal(map[string]string{"summary": summary})
	return output.LLMToolCall{Arguments: args}
}

func TestUngatedDoneStopsTheLoop(t *testing.T) {
	t.Parallel()
	out, err := donetool.New().Execute(context.Background(), call("finished"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !out.Abort || string(out.StopReason) != string(ticketexecution.StoppedReasonDone) {
		t.Fatalf("done must end the run: %+v", out)
	}
}

// A blocked done keeps the loop alive on purpose: the agent is usually one tool
// call from being correct, and aborting would fail work that is nearly right.
func TestBlockedDoneFeedsBackWithoutAborting(t *testing.T) {
	t.Parallel()
	gate := func(context.Context) (bool, string) { return false, "NAOKIFILE was not built" }

	out, err := donetool.New().WithGate(gate).Execute(context.Background(), call("finished"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if out.Abort {
		t.Fatal("a blocked done must not end the run")
	}
	if !strings.Contains(out.Content, "NAOKIFILE was not built") {
		t.Fatalf("the agent needs the reason to act on, got %q", out.Content)
	}
}

func TestSatisfiedGateLetsDoneThrough(t *testing.T) {
	t.Parallel()
	gate := func(context.Context) (bool, string) { return true, "" }

	out, err := donetool.New().WithGate(gate).Execute(context.Background(), call("finished"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !out.Abort || out.Content != "finished" {
		t.Fatalf("done should complete normally: %+v", out)
	}
}
