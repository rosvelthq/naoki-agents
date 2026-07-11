package library_test

import (
	"encoding/json"
	"testing"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func TestEncodeDecode_AssistantWithTools(t *testing.T) {
	author, raw, err := sendlib.EncodeLLMMessage(output.LLMMessage{
		Role:    output.LLMRoleAssistant,
		Content: "Working on it.",
		ToolCalls: []output.LLMToolCall{{
			ID:        "c1",
			Name:      "write_file",
			Arguments: json.RawMessage(`{"path":"a.ts"}`),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if author != ticket.AuthorAgent {
		t.Fatalf("author=%s", author)
	}
	msg, ok := sendlib.DecodeMessage(ticket.Message{Author: author, Message: raw})
	if !ok {
		t.Fatal("decode failed")
	}
	if msg.Content != "Working on it." || len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Name != "write_file" {
		t.Fatalf("got %+v", msg)
	}
}

func TestEncodeDecode_ToolResult(t *testing.T) {
	author, raw, err := sendlib.EncodeLLMMessage(output.LLMMessage{
		Role:    output.LLMMessageRole("tool:c1"),
		Content: "ok",
	})
	if err != nil {
		t.Fatal(err)
	}
	if author != ticket.AuthorSystem {
		t.Fatalf("author=%s", author)
	}
	msg, ok := sendlib.DecodeMessage(ticket.Message{Author: author, Message: raw})
	if !ok || string(msg.Role) != "tool:c1" || msg.Content != "ok" {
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
