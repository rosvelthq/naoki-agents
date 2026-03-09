package services

import (
	"context"
	"testing"

	"naokiagents/core/ports"
)

func TestContextManager_Accumulation(t *testing.T) {
	cm := NewContextManager(6, 20)

	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "hello"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleAssistant, Content: "hi"})

	if cm.MessageCount() != 2 {
		t.Errorf("expected 2 messages, got %d", cm.MessageCount())
	}

	msgs := cm.GetMessages()
	if len(msgs) != 2 {
		t.Errorf("expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Content != "hello" {
		t.Errorf("expected 'hello', got %q", msgs[0].Content)
	}
}

func TestContextManager_ShouldSummarize(t *testing.T) {
	cm := NewContextManager(6, 5)

	for i := 0; i < 4; i++ {
		cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "msg"})
	}
	if cm.ShouldSummarize() {
		t.Error("should not summarize with 4 messages and threshold 5")
	}

	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "msg"})
	if !cm.ShouldSummarize() {
		t.Error("should summarize with 5 messages and threshold 5")
	}
}

func TestContextManager_Summarize(t *testing.T) {
	cm := NewContextManager(2, 5)

	// Add 5 messages
	for i := 0; i < 5; i++ {
		cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "message"})
	}
	cm.AddArtifact("important artifact")

	// Mock LLM that returns a summary
	llm := &mockLLMClient{
		responses: []ports.LLMResponse{
			{Content: "summary of conversation", FinishReason: ports.FinishStop},
		},
	}

	err := cm.Summarize(context.Background(), llm)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should have 3 messages: summary + 2 recent
	if cm.MessageCount() != 3 {
		t.Errorf("expected 3 messages after summarization, got %d", cm.MessageCount())
	}

	msgs := cm.GetMessages()
	if msgs[0].Role != ports.RoleUser {
		t.Errorf("expected summary as user message, got role %s", msgs[0].Role)
	}
	if msgs[0].Content == "" {
		t.Error("expected non-empty summary")
	}
}

func TestContextManager_SummarizePreservesRecent(t *testing.T) {
	cm := NewContextManager(3, 4)

	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "old1"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "old2"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent1"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent2"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent3"})

	llm := &mockLLMClient{
		responses: []ports.LLMResponse{
			{Content: "summarized", FinishReason: ports.FinishStop},
		},
	}

	err := cm.Summarize(context.Background(), llm)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	msgs := cm.GetMessages()
	// 1 summary + 3 recent
	if len(msgs) != 4 {
		t.Fatalf("expected 4 messages, got %d", len(msgs))
	}
	// Recent messages should be preserved
	if msgs[1].Content != "recent1" {
		t.Errorf("expected 'recent1', got %q", msgs[1].Content)
	}
	if msgs[2].Content != "recent2" {
		t.Errorf("expected 'recent2', got %q", msgs[2].Content)
	}
	if msgs[3].Content != "recent3" {
		t.Errorf("expected 'recent3', got %q", msgs[3].Content)
	}
}
