package ticketloop_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/agentloop/ticketloop"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	websearch "naokiagents/service/core/application/library/tools/namespaces/web/websearch"
	"naokiagents/service/core/ports/output"
)

type recordingBroadcast struct {
	updates []broadcastutil.TicketJobUpdate
}

func (r *recordingBroadcast) Publish(_ context.Context, envelopes ...interfaces.BroadcastEnvelope) error {
	for _, env := range envelopes {
		if u, ok := env.(broadcastutil.TicketJobUpdate); ok {
			r.updates = append(r.updates, u)
		}
	}
	return nil
}

func TestBroadcastRunEvents_UsesHumanToolStrings(t *testing.T) {
	broadcast := &recordingBroadcast{}
	tool := websearch.New(nil)
	events := ticketloop.BroadcastRunEvents(
		broadcast,
		nil,
		[]string{"ticket-1"},
		"job-1",
		"TICKETS_EXECUTION",
	)

	rawArgs := json.RawMessage(`{"query":"secret search terms","count":5}`)
	events.OnToolCall(context.Background(), agentloopsvc.ToolCallEvent{
		Call: output.LLMToolCall{Name: websearch.Name, Arguments: rawArgs},
		Tool: tool,
	})
	events.OnToolResult(context.Background(), agentloopsvc.ToolResultEvent{
		Call:   output.LLMToolCall{Name: websearch.Name},
		Tool:   tool,
		Output: agentloopsvc.ToolOutput{Content: `{"results":[{"title":"x"}]}`},
	})

	if len(broadcast.updates) != 2 {
		t.Fatalf("updates = %d, want 2", len(broadcast.updates))
	}
	if broadcast.updates[0].Action != "tool."+websearch.Name {
		t.Fatalf("action = %q, want tool.%s", broadcast.updates[0].Action, websearch.Name)
	}
	if broadcast.updates[0].Details != "secret search terms" {
		t.Fatalf("call details = %q, want human query only", broadcast.updates[0].Details)
	}
	if broadcast.updates[0].Details == string(rawArgs) {
		t.Fatal("call details must not expose raw JSON arguments")
	}
	if broadcast.updates[1].Details != "ok" {
		t.Fatalf("result details = %q, want ok", broadcast.updates[1].Details)
	}
	if broadcast.updates[1].Details == `{"results":[{"title":"x"}]}` {
		t.Fatal("result details must not expose tool output content")
	}
}

func TestBroadcastRunEvents_TruncatesToolErrors(t *testing.T) {
	broadcast := &recordingBroadcast{}
	tool := websearch.New(nil)
	events := ticketloop.BroadcastRunEvents(
		broadcast,
		nil,
		[]string{"ticket-1"},
		"job-1",
		"TICKETS_EXECUTION",
	)
	longErr := errors.New(string(make([]byte, 200)))
	events.OnToolResult(context.Background(), agentloopsvc.ToolResultEvent{
		Call: output.LLMToolCall{Name: websearch.Name},
		Tool: tool,
		Err:  longErr,
	})
	if len(broadcast.updates) != 1 {
		t.Fatalf("updates = %d, want 1", len(broadcast.updates))
	}
	if len(broadcast.updates[0].Details) > 120 {
		t.Fatalf("error details length = %d, want <= 120", len(broadcast.updates[0].Details))
	}
}

func TestBroadcastRunEvents_NilServiceIsNoop(t *testing.T) {
	events := ticketloop.BroadcastRunEvents(nil, nil, []string{"ticket-1"}, "job-1", "KIND")
	if events.OnToolCall != nil || events.OnToolResult != nil {
		t.Fatal("expected empty run events")
	}
}

func TestBroadcastRunEvents_StopReasonInResult(t *testing.T) {
	broadcast := &recordingBroadcast{}
	tool := websearch.New(nil)
	events := ticketloop.BroadcastRunEvents(
		broadcast,
		nil,
		[]string{"ticket-1"},
		"job-1",
		"TICKETS_EXECUTION",
	)
	events.OnToolResult(context.Background(), agentloopsvc.ToolResultEvent{
		Call:   output.LLMToolCall{Name: websearch.Name},
		Tool:   tool,
		Output: agentloopsvc.ToolOutput{StopReason: agentloopsvc.StopDone},
	})
	if broadcast.updates[0].Details != string(agentloopsvc.StopDone) {
		t.Fatalf("details = %q, want DONE", broadcast.updates[0].Details)
	}
}

func TestBroadcastRunEvents_UnknownToolFallsBackToName(t *testing.T) {
	broadcast := &recordingBroadcast{}
	events := ticketloop.BroadcastRunEvents(
		broadcast,
		nil,
		[]string{"ticket-1"},
		"job-1",
		"TICKETS_EXECUTION",
	)
	events.OnToolCall(context.Background(), agentloopsvc.ToolCallEvent{
		Call: output.LLMToolCall{Name: "unknown_tool"},
	})
	if broadcast.updates[0].Details != "unknown_tool" {
		t.Fatalf("details = %q, want tool name fallback", broadcast.updates[0].Details)
	}
}
