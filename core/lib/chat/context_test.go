package chat

import "testing"

func TestNewContextManager_InitialMessage(t *testing.T) {
	ctx := NewContextManager("system", "user task")
	msgs := ctx.Messages()
	if len(msgs) != 1 {
		t.Fatalf("Messages: got %d, want 1", len(msgs))
	}
	if msgs[0].Role != "user" || msgs[0].TextContent() != "user task" {
		t.Errorf("first message: got role=%q text=%q", msgs[0].Role, msgs[0].TextContent())
	}
	if ctx.System() != "system" {
		t.Errorf("System(): got %q", ctx.System())
	}
}

func TestContextManager_AddAssistantAndAddUser(t *testing.T) {
	ctx := NewContextManager("sys", "task")
	ctx.AddAssistant("assistant reply")
	ctx.AddUser("tool result")
	msgs := ctx.Messages()
	if len(msgs) != 3 {
		t.Fatalf("Messages: got %d, want 3", len(msgs))
	}
	if msgs[1].Role != "assistant" || msgs[1].TextContent() != "assistant reply" {
		t.Errorf("second message: got role=%q text=%q", msgs[1].Role, msgs[1].TextContent())
	}
	if msgs[2].Role != "user" || msgs[2].TextContent() != "tool result" {
		t.Errorf("third message: got role=%q text=%q", msgs[2].Role, msgs[2].TextContent())
	}
}

func TestContextManager_AddResponse(t *testing.T) {
	ctx := NewContextManager("sys", "task")
	resp := &Response{
		Parts: []Part{
			TextPart("thinking about it..."),
			ToolUsePart("call_1", "read_file", map[string]interface{}{"path": "foo.go"}),
		},
		StopReason: "tool_use",
	}
	ctx.AddResponse(resp)
	msgs := ctx.Messages()
	if len(msgs) != 2 {
		t.Fatalf("Messages: got %d, want 2", len(msgs))
	}
	m := msgs[1]
	if m.Role != "assistant" {
		t.Errorf("role: got %q, want assistant", m.Role)
	}
	if len(m.Parts) != 2 {
		t.Fatalf("parts: got %d, want 2", len(m.Parts))
	}
	if m.Parts[0].Type != "text" || m.Parts[0].Text != "thinking about it..." {
		t.Errorf("part[0]: %+v", m.Parts[0])
	}
	if m.Parts[1].Type != "tool_use" || m.Parts[1].ToolName != "read_file" {
		t.Errorf("part[1]: %+v", m.Parts[1])
	}
}

func TestContextManager_AddToolResults(t *testing.T) {
	ctx := NewContextManager("sys", "task")
	ctx.AddToolResults([]Part{
		ToolResultPart("call_1", "read_file", "file contents here", false),
		ToolResultPart("call_2", "bash", "error: not found", true),
	})
	msgs := ctx.Messages()
	if len(msgs) != 2 {
		t.Fatalf("Messages: got %d, want 2", len(msgs))
	}
	m := msgs[1]
	if m.Role != "user" {
		t.Errorf("role: got %q, want user", m.Role)
	}
	if len(m.Parts) != 2 {
		t.Fatalf("parts: got %d, want 2", len(m.Parts))
	}
	if m.Parts[0].ToolResultID != "call_1" || m.Parts[0].ToolResultOutput != "file contents here" {
		t.Errorf("part[0]: %+v", m.Parts[0])
	}
	if !m.Parts[1].ToolResultError {
		t.Error("part[1] should be error")
	}
}

func TestResponse_Text(t *testing.T) {
	r := &Response{Parts: []Part{
		TextPart("hello "),
		ToolUsePart("id", "tool", nil),
		TextPart("world"),
	}}
	if got := r.Text(); got != "hello world" {
		t.Errorf("Text(): got %q", got)
	}
}

func TestResponse_HasToolUse(t *testing.T) {
	textOnly := TextResponse("just text")
	if textOnly.HasToolUse() {
		t.Error("text-only response should not have tool use")
	}

	withTool := &Response{Parts: []Part{
		ToolUsePart("id", "bash", map[string]interface{}{"command": "ls"}),
	}}
	if !withTool.HasToolUse() {
		t.Error("response with tool_use should have tool use")
	}
}

func TestTextResponse(t *testing.T) {
	r := TextResponse("hello")
	if r.Text() != "hello" {
		t.Errorf("got %q", r.Text())
	}
	if r.StopReason != "end_turn" {
		t.Errorf("stop_reason: got %q", r.StopReason)
	}
}
