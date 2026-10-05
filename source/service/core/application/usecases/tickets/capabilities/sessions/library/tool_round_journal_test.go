package library_test

import (
	"encoding/json"
	"testing"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/ports/output"
)

func TestToolRoundJournal_FlushesAtomically(t *testing.T) {
	t.Parallel()
	j := &sendlib.ToolRoundJournal{}
	asst := output.LLMMessage{
		Role: output.LLMRoleAssistant,
		ToolCalls: []output.LLMToolCall{
			{ID: "a", Name: "write_file", Arguments: json.RawMessage(`{}`)},
			{ID: "b", Name: "edit_file", Arguments: json.RawMessage(`{}`)},
		},
	}
	if got := j.Push(asst); len(got) != 0 {
		t.Fatalf("hold assistant, got %d", len(got))
	}
	if got := j.Push(output.LLMMessage{Role: output.LLMMessageRole("tool:a"), Content: "wa"}); len(got) != 0 {
		t.Fatalf("hold after first tool, got %d", len(got))
	}
	got := j.Push(output.LLMMessage{Role: output.LLMMessageRole("tool:b"), Content: "wb"})
	if len(got) != 3 {
		t.Fatalf("flush len=%d want 3", len(got))
	}
	if got[0].Role != output.LLMRoleAssistant || got[1].Role != output.LLMMessageRole("tool:a") || got[2].Role != output.LLMMessageRole("tool:b") {
		t.Fatalf("order %+v", got)
	}
}

func TestToolRoundJournal_SealIncomplete(t *testing.T) {
	t.Parallel()
	j := &sendlib.ToolRoundJournal{}
	_ = j.Push(output.LLMMessage{
		Role: output.LLMRoleAssistant,
		ToolCalls: []output.LLMToolCall{
			{ID: "a", Name: "write_file", Arguments: json.RawMessage(`{}`)},
			{ID: "b", Name: "shell_run", Arguments: json.RawMessage(`{}`)},
		},
	})
	_ = j.Push(output.LLMMessage{Role: output.LLMMessageRole("tool:a"), Content: "ok"})
	got := j.Seal()
	if len(got) != 3 {
		t.Fatalf("seal len=%d want 3", len(got))
	}
	if got[2].Role != output.LLMMessageRole("tool:b") {
		t.Fatalf("missing synthetic b: %+v", got[2])
	}
}
