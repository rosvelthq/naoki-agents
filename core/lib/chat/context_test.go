package chat

import (
	"encoding/json"
	"testing"
)

func TestNewContextManager_InitialMessage(t *testing.T) {
	ctx := NewContextManager("system", "user task")
	msgs := ctx.Messages()
	if len(msgs) != 1 {
		t.Fatalf("Messages: got %d, want 1", len(msgs))
	}
	if msgs[0].Role != "user" || msgs[0].Content != "user task" {
		t.Errorf("first message: got role=%q content=%q", msgs[0].Role, msgs[0].Content)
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
	if msgs[1].Role != "assistant" || msgs[1].Content != "assistant reply" {
		t.Errorf("second message: got role=%q content=%q", msgs[1].Role, msgs[1].Content)
	}
	if msgs[2].Role != "user" || msgs[2].Content != "tool result" {
		t.Errorf("third message: got role=%q content=%q", msgs[2].Role, msgs[2].Content)
	}
}

func TestBuildRequestBody_ValidJSON(t *testing.T) {
	ctx := NewContextManager("sys prompt", "do something")
	ctx.AddAssistant("ok")
	body, err := ctx.BuildRequestBody("claude-1", 1024)
	if err != nil {
		t.Fatalf("BuildRequestBody: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("body not valid JSON: %v", err)
	}
	if decoded["model"] != "claude-1" {
		t.Errorf("model: got %v", decoded["model"])
	}
	if decoded["system"] != "sys prompt" {
		t.Errorf("system: got %v", decoded["system"])
	}
	msgs, ok := decoded["messages"].([]interface{})
	if !ok || len(msgs) != 2 {
		t.Errorf("messages: got %v", decoded["messages"])
	}
}
