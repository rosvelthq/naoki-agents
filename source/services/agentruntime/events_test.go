package agentruntime

import (
	"context"
	"errors"
	"testing"

	"naokiagents/platform/llm"
)

func TestMergeEventsChainsFlowControlHooks(t *testing.T) {
	firstErr := errors.New("first")
	merged := MergeEvents(
		RunEvents{PullInboundMessages: func(context.Context) ([]llm.Message, error) { return []llm.Message{{Content: "one"}}, nil }, ShouldStop: func(context.Context) (bool, error) { return false, nil }},
		RunEvents{PullInboundMessages: func(context.Context) ([]llm.Message, error) { return []llm.Message{{Content: "two"}}, nil }, ShouldStop: func(context.Context) (bool, error) { return true, nil }},
	)
	got, err := merged.PullInboundMessages(context.Background())
	if err != nil || len(got) != 2 || got[0].Content != "one" || got[1].Content != "two" {
		t.Fatalf("messages = %#v, %v", got, err)
	}
	stop, err := merged.ShouldStop(context.Background())
	if err != nil || !stop {
		t.Fatalf("ShouldStop = %v, %v", stop, err)
	}
	merged = MergeEvents(RunEvents{ShouldStop: func(context.Context) (bool, error) { return false, firstErr }}, RunEvents{ShouldStop: func(context.Context) (bool, error) { return true, nil }})
	if _, err := merged.ShouldStop(context.Background()); !errors.Is(err, firstErr) {
		t.Fatalf("err = %v, want %v", err, firstErr)
	}
}
