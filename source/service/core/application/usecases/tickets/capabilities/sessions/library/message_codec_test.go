package library_test

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/library/askuser"
	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func TestEncodeDecode_AssistantWithTools(t *testing.T) {
	row, err := sendlib.EncodeLLMMessage(output.LLMMessage{
		Role:    output.LLMRoleAssistant,
		Content: "Working on it.",
		ToolCalls: []output.LLMToolCall{{
			ID:        "c1",
			Name:      "write_file",
			Arguments: json.RawMessage(`{"path":"a.ts"}`),
		}},
	}, sendlib.EncodeHint{
		PreviewByCallID: map[string]string{"c1": "write a.ts"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if row.Author != ticket.AuthorAgent || row.Kind != ticket.MessageKindAssistant {
		t.Fatalf("got author=%s kind=%s", row.Author, row.Kind)
	}
	if row.Message != "Working on it." || len(row.ToolCalls) != 1 {
		t.Fatalf("got %+v", row)
	}
	if row.ToolCalls[0].HumanPreview != "write a.ts" {
		t.Fatalf("human preview=%q", row.ToolCalls[0].HumanPreview)
	}
	msg, ok := sendlib.DecodeMessage(row)
	if !ok {
		t.Fatal("decode failed")
	}
	if msg.Content != "Working on it." || len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Name != "write_file" {
		t.Fatalf("got %+v", msg)
	}
}

func TestEncodeDecode_ToolResult_HumanVsLLM_AndName(t *testing.T) {
	secret := `{"token":"super-secret"}`
	row, err := sendlib.EncodeLLMMessage(output.LLMMessage{
		Role:    output.LLMMessageRole("tool:c1"),
		Content: secret,
	}, sendlib.EncodeHint{
		HumanBody:    "ok",
		NameByCallID: map[string]string{"c1": "write_file"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if row.Author != ticket.AuthorSystem || row.Kind != ticket.MessageKindToolResult {
		t.Fatalf("got author=%s kind=%s", row.Author, row.Kind)
	}
	if row.Message != "ok" {
		t.Fatalf("human body=%q, want ok", row.Message)
	}
	if row.LLMContent == nil || *row.LLMContent != secret {
		t.Fatalf("llm_content=%v", row.LLMContent)
	}
	if row.ToolCallID == nil || *row.ToolCallID != "c1" {
		t.Fatalf("tool_call_id=%v", row.ToolCallID)
	}
	if row.ToolName == nil || *row.ToolName != "write_file" {
		t.Fatalf("tool_name=%v", row.ToolName)
	}
	msg, ok := sendlib.DecodeMessage(row)
	if !ok || string(msg.Role) != "tool:c1" || msg.Content != secret {
		t.Fatalf("got %+v ok=%v", msg, ok)
	}
}

func TestDecode_LegacyPlainAndSkipsToolCallsStub(t *testing.T) {
	msg, ok := sendlib.DecodeMessage(ticket.Message{Author: ticket.AuthorUser, Message: "hello"})
	if !ok || msg.Content != "hello" {
		t.Fatalf("legacy prose: %+v", msg)
	}
	_, ok = sendlib.DecodeMessage(ticket.Message{Author: ticket.AuthorAgent, Message: "tool_calls:2"})
	if ok {
		t.Fatal("tool_calls stub must be skipped for LLM history")
	}
}

func TestEncodeUserProse(t *testing.T) {
	row, err := sendlib.EncodeUserProse(" hi ")
	if err != nil {
		t.Fatal(err)
	}
	if row.Kind != ticket.MessageKindProse || row.Message != "hi" || row.Author != ticket.AuthorUser {
		t.Fatalf("got %+v", row)
	}
}

func TestParseAskUserInteraction(t *testing.T) {
	got := askuser.ParseInteraction("naoki_ask_user", `{"question":"Ship it?","kind":"confirm"}`)
	if got == nil || got.Question != "Ship it?" || got.Kind != "confirm" {
		t.Fatalf("got %+v", got)
	}
	if askuser.ParseInteraction("other", `{"question":"x"}`) != nil {
		t.Fatal("expected nil for non-ask tool")
	}
}
