package library_test

import (
	"encoding/json"
	"strings"
	"testing"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send/library"
	"naokiagents/service/core/ports/output"
)

func TestRepairToolHistory_FillsMissingToolResults(t *testing.T) {
	t.Parallel()
	in := []output.LLMMessage{
		{Role: output.LLMRoleUser, Content: "hi"},
		{
			Role:    output.LLMRoleAssistant,
			Content: "working",
			ToolCalls: []output.LLMToolCall{
				{ID: "call_a", Name: "shell_run", Arguments: json.RawMessage(`{}`)},
				{ID: "call_b", Name: "read_file", Arguments: json.RawMessage(`{}`)},
			},
		},
		{Role: output.LLMMessageRole("tool:call_a"), Content: `{"ok":true}`},
		// call_b missing — previous turn interrupted
		{Role: output.LLMRoleUser, Content: "sigues ahí?"},
	}
	out := sendlib.RepairToolHistory(in)
	if len(out) < 5 {
		t.Fatalf("len=%d, want at least 5 (synthetic tool result)", len(out))
	}
	var sawB bool
	for _, m := range out {
		if m.Role == output.LLMMessageRole("tool:call_b") {
			sawB = true
			if !strings.Contains(m.Content, "missing tool result") {
				t.Fatalf("synthetic content = %q", m.Content)
			}
		}
	}
	if !sawB {
		t.Fatal("expected synthetic tool:call_b")
	}
}

func TestRepairToolHistory_DropsOrphanToolResults(t *testing.T) {
	t.Parallel()
	in := []output.LLMMessage{
		{Role: output.LLMMessageRole("tool:orphan"), Content: "nope"},
		{Role: output.LLMRoleUser, Content: "hi"},
	}
	out := sendlib.RepairToolHistory(in)
	if len(out) != 1 || out[0].Role != output.LLMRoleUser {
		t.Fatalf("got %+v", out)
	}
}

func TestTruncateByTokens_DoesNotSplitToolGroup(t *testing.T) {
	t.Parallel()
	in := []output.LLMMessage{
		{Role: output.LLMRoleUser, Content: strings.Repeat("u", 400)},
		{
			Role: output.LLMRoleAssistant,
			ToolCalls: []output.LLMToolCall{
				{ID: "c1", Name: "shell_run", Arguments: json.RawMessage(`{"command":"x"}`)},
			},
		},
		{Role: output.LLMMessageRole("tool:c1"), Content: strings.Repeat("r", 400)},
		{Role: output.LLMRoleUser, Content: "next"},
	}
	// Budget large enough for the tool group + "next", but not the first user.
	out := sendlib.TruncateByTokens(in, 250)
	out = sendlib.RepairToolHistory(out)
	var sawAssistant, sawTool bool
	for _, m := range out {
		if m.Role == output.LLMRoleAssistant && len(m.ToolCalls) > 0 {
			sawAssistant = true
		}
		if m.Role == output.LLMMessageRole("tool:c1") {
			sawTool = true
		}
	}
	if sawAssistant != sawTool {
		t.Fatalf("tool group split: assistant=%v tool=%v out=%+v", sawAssistant, sawTool, out)
	}
}
