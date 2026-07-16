package library_test

import (
	"encoding/json"
	"strings"
	"testing"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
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

func TestRepairToolHistory_KeepsAskUserToolResult(t *testing.T) {
	t.Parallel()
	in := []output.LLMMessage{
		{Role: output.LLMRoleUser, Content: "ask me"},
		{
			Role: output.LLMRoleAssistant,
			ToolCalls: []output.LLMToolCall{
				{ID: "ask1", Name: "naoki_ask_user", Arguments: json.RawMessage(`{"question":"ok?"}`)},
			},
		},
		{Role: output.LLMMessageRole("tool:ask1"), Content: "Yes, go ahead."},
	}
	out := sendlib.RepairToolHistory(in)
	if len(out) != 3 {
		t.Fatalf("len=%d want 3, got %+v", len(out), out)
	}
	if out[2].Role != output.LLMMessageRole("tool:ask1") || out[2].Content != "Yes, go ahead." {
		t.Fatalf("ask_user tool result dropped/changed: %+v", out[2])
	}
}

func TestRepairToolHistory_ReclaimsDelayedAskUserResult(t *testing.T) {
	t.Parallel()
	// Mirrors the broken session: USER prose between ask and answer, then a
	// later orphan tool_result for the same call id.
	in := []output.LLMMessage{
		{Role: output.LLMRoleUser, Content: "demo?"},
		{
			Role:    output.LLMRoleAssistant,
			Content: "confirm:",
			ToolCalls: []output.LLMToolCall{
				{ID: "ask_confirm", Name: "naoki_ask_user", Arguments: json.RawMessage(`{"kind":"confirm","question":"ok?"}`)},
			},
		},
		{Role: output.LLMRoleUser, Content: "use the tool"},
		{
			Role:    output.LLMRoleAssistant,
			Content: "choice:",
			ToolCalls: []output.LLMToolCall{
				{ID: "ask_choice", Name: "naoki_ask_user", Arguments: json.RawMessage(`{"kind":"choice","question":"what?"}`)},
			},
		},
		{Role: output.LLMMessageRole("tool:ask_choice"), Content: "Nada, solo estaba curioseando"},
		{Role: output.LLMMessageRole("tool:ask_confirm"), Content: "No, cancel that."},
	}
	out := sendlib.RepairToolHistory(in)
	var confirmAfter, choiceAfter bool
	for i, m := range out {
		if m.Role != output.LLMRoleAssistant || len(m.ToolCalls) == 0 {
			continue
		}
		id := m.ToolCalls[0].ID
		if i+1 >= len(out) || !strings.HasPrefix(string(out[i+1].Role), "tool:") {
			t.Fatalf("assistant %s not followed by tool message: %+v", id, out)
		}
		if out[i+1].Role != output.LLMMessageRole("tool:"+id) {
			t.Fatalf("assistant %s followed by %s, want tool:%s", id, out[i+1].Role, id)
		}
		switch id {
		case "ask_confirm":
			confirmAfter = out[i+1].Content == "No, cancel that."
		case "ask_choice":
			choiceAfter = out[i+1].Content == "Nada, solo estaba curioseando"
		}
	}
	if !confirmAfter || !choiceAfter {
		t.Fatalf("delayed results not reclaimed: confirm=%v choice=%v out=%+v", confirmAfter, choiceAfter, out)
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
