package agentloop

import (
	"context"
	"errors"
	"testing"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime"
)

func TestMergeRunEvents_nilWhenEmpty(t *testing.T) {
	if got := MergeRunEvents(agentloopsvc.RunEvents{}); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
	if got := MergeRunEvents(); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}

func TestMergeRunEvents_chainsInOrder(t *testing.T) {
	var order []string
	first := agentloopsvc.RunEvents{
		OnConversationAppend: func(context.Context, output.LLMMessage) error {
			order = append(order, "first-append")
			return nil
		},
		OnTurn: func(context.Context, agentloopsvc.TurnEvent) {
			order = append(order, "first-turn")
		},
		OnToolCall: func(context.Context, agentloopsvc.ToolCallEvent) {
			order = append(order, "first-call")
		},
		OnToolResult: func(context.Context, agentloopsvc.ToolResultEvent) {
			order = append(order, "first-result")
		},
		OnFinished: func(context.Context, agentruntime.Result) {
			order = append(order, "first-finished")
		},
	}
	second := agentloopsvc.RunEvents{
		OnConversationAppend: func(context.Context, output.LLMMessage) error {
			order = append(order, "second-append")
			return nil
		},
		OnTurn: func(context.Context, agentloopsvc.TurnEvent) {
			order = append(order, "second-turn")
		},
		OnToolCall: func(context.Context, agentloopsvc.ToolCallEvent) {
			order = append(order, "second-call")
		},
		OnToolResult: func(context.Context, agentloopsvc.ToolResultEvent) {
			order = append(order, "second-result")
		},
		OnFinished: func(context.Context, agentruntime.Result) {
			order = append(order, "second-finished")
		},
	}

	merged := MergeRunEvents(first, second)
	if merged == nil {
		t.Fatal("merged is nil")
	}

	ctx := context.Background()
	if err := merged.OnConversationAppend(ctx, output.LLMMessage{}); err != nil {
		t.Fatalf("OnConversationAppend: %v", err)
	}
	merged.OnTurn(ctx, agentloopsvc.TurnEvent{Iteration: 1})
	merged.OnToolCall(ctx, agentloopsvc.ToolCallEvent{Iteration: 1})
	merged.OnToolResult(ctx, agentloopsvc.ToolResultEvent{Iteration: 1})
	merged.OnFinished(ctx, agentruntime.Result{StopReason: agentloopsvc.StopDone})

	want := []string{
		"first-append", "second-append",
		"first-turn", "second-turn",
		"first-call", "second-call",
		"first-result", "second-result",
		"first-finished", "second-finished",
	}
	if len(order) != len(want) {
		t.Fatalf("order len %d, want %d: %v", len(order), len(want), order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order[%d]=%q, want %q (full: %v)", i, order[i], want[i], order)
		}
	}
}

func TestMergeRunEvents_ChainsConversationAppend(t *testing.T) {
	var order []string
	merged := MergeRunEvents(
		agentloopsvc.RunEvents{
			OnConversationAppend: func(context.Context, output.LLMMessage) error {
				order = append(order, "first")
				return nil
			},
		},
		agentloopsvc.RunEvents{
			OnConversationAppend: func(context.Context, output.LLMMessage) error {
				order = append(order, "second")
				return nil
			},
		},
	)
	if merged == nil || merged.OnConversationAppend == nil {
		t.Fatal("expected merged append callback")
	}
	if err := merged.OnConversationAppend(context.Background(), output.LLMMessage{}); err != nil {
		t.Fatalf("OnConversationAppend: %v", err)
	}
	if len(order) != 2 || order[0] != "first" || order[1] != "second" {
		t.Fatalf("order = %v", order)
	}
}

func TestMergeRunEvents_ConversationAppendStopsOnError(t *testing.T) {
	wantErr := errors.New("first failed")
	var order []string
	merged := MergeRunEvents(
		agentloopsvc.RunEvents{
			OnConversationAppend: func(context.Context, output.LLMMessage) error {
				order = append(order, "first")
				return wantErr
			},
		},
		agentloopsvc.RunEvents{
			OnConversationAppend: func(context.Context, output.LLMMessage) error {
				order = append(order, "second")
				return nil
			},
		},
	)
	if merged == nil || merged.OnConversationAppend == nil {
		t.Fatal("expected merged append callback")
	}
	if err := merged.OnConversationAppend(context.Background(), output.LLMMessage{}); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
	if len(order) != 1 || order[0] != "first" {
		t.Fatalf("order = %v", order)
	}
}

func TestMergeRunEvents_singlePart(t *testing.T) {
	called := false
	part := agentloopsvc.RunEvents{
		OnTurn: func(context.Context, agentloopsvc.TurnEvent) { called = true },
	}
	merged := MergeRunEvents(part)
	if merged == nil || merged.OnTurn == nil {
		t.Fatal("expected merged OnTurn")
	}
	merged.OnTurn(context.Background(), agentloopsvc.TurnEvent{})
	if !called {
		t.Fatal("OnTurn was not called")
	}
}
