package library

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/ports/output"
)

func toolCallsMsg(text string, ids ...string) output.LLMMessage {
	calls := make([]output.LLMToolCall, 0, len(ids))
	for _, id := range ids {
		calls = append(calls, output.LLMToolCall{ID: id, Name: "some_tool", Arguments: json.RawMessage("{}")})
	}
	return output.LLMMessage{Role: output.LLMRoleAssistant, Content: text, ToolCalls: calls}
}

func toolResultMsg(id, out string) output.LLMMessage {
	return output.LLMMessage{Role: output.LLMMessageRole("tool:" + id), Content: out}
}

func userMsg(text string) output.LLMMessage {
	return output.LLMMessage{Role: output.LLMRoleUser, Content: text}
}

// assertResolved fails if any assistant tool_calls message is not immediately
// followed by a tool result for every call id — the exact invariant DeepSeek and
// OpenAI enforce.
func assertResolved(t *testing.T, msgs []output.LLMMessage) {
	t.Helper()
	for i := 0; i < len(msgs); i++ {
		m := msgs[i]
		if m.Role != output.LLMRoleAssistant || len(m.ToolCalls) == 0 {
			continue
		}
		pending := map[string]struct{}{}
		for _, tc := range m.ToolCalls {
			pending[tc.ID] = struct{}{}
		}
		j := i + 1
		for j < len(msgs) {
			id, ok := toolResultCallID(msgs[j].Role)
			if !ok {
				break
			}
			delete(pending, id)
			j++
		}
		if len(pending) != 0 {
			t.Fatalf("assistant tool_calls at %d left unresolved ids %v", i, pending)
		}
	}
}

func TestRepairToolHistory_HITLAskUserLeftOpen(t *testing.T) {
	// Turn ended on naoki_ask_user: assistant tool_calls, then the user's next
	// message with no tool result. This is the reported DeepSeek 400.
	in := []output.LLMMessage{
		userMsg("build me a thing"),
		toolCallsMsg("which framework?", "call_1"),
		userMsg("use next.js"),
	}
	out := RepairToolHistory(in)
	assertResolved(t, out)
}

func TestRepairToolHistory_InterruptedTurnMissingResult(t *testing.T) {
	// Crash/lease timeout between persisting the assistant and its tool result.
	in := []output.LLMMessage{
		userMsg("go"),
		toolCallsMsg("", "call_a", "call_b"),
		toolResultMsg("call_a", "ok"),
		// call_b result never persisted.
	}
	out := RepairToolHistory(in)
	assertResolved(t, out)
}

func TestRepairToolHistory_DropsOrphanResult(t *testing.T) {
	// Truncation cut the assistant tool_calls but kept a trailing result.
	in := []output.LLMMessage{
		toolResultMsg("call_x", "orphan"),
		userMsg("hello"),
	}
	out := RepairToolHistory(in)
	assertResolved(t, out)
	for _, m := range out {
		if _, ok := toolResultCallID(m.Role); ok {
			t.Fatalf("orphan tool result was not dropped: %+v", m)
		}
	}
}

func TestRepairToolHistory_KeepsHealthyHistoryStable(t *testing.T) {
	in := []output.LLMMessage{
		userMsg("go"),
		toolCallsMsg("", "call_1"),
		toolResultMsg("call_1", "done"),
		output.LLMMessage{Role: output.LLMRoleAssistant, Content: "all set"},
	}
	out := RepairToolHistory(in)
	assertResolved(t, out)
	if len(out) != len(in) {
		t.Fatalf("healthy history changed length: got %d want %d", len(out), len(in))
	}
}
