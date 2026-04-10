package muttsu1

import (
	"context"
	"testing"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

func TestContextManager_Accumulation(t *testing.T) {
	cm := NewContextManager(6, 20, 100_000)

	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "hello"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleAssistant, Content: "hi"})

	msgs := cm.GetMessages()
	if len(msgs) != 2 {
		t.Errorf("expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Content != "hello" {
		t.Errorf("expected 'hello', got %q", msgs[0].Content)
	}
}

func TestContextManager_ShouldSummarize(t *testing.T) {
	cm := NewContextManager(6, 5, 100_000)

	for i := 0; i < 4; i++ {
		cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "msg"})
	}
	if cm.ShouldSummarize() {
		t.Error("should not summarize with 4 messages and threshold 5")
	}

	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "msg"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "msg"})
	if !cm.ShouldSummarize() {
		t.Error("should summarize with 6 messages and maxMessages 5")
	}
}

// testLLMClient is a simple mock for context_manager tests.
type testLLMClient struct {
	responses []ports.LLMResponse
	callIdx   int
}

func (m *testLLMClient) SendMessage(_ context.Context, _ []ports.LLMMessage, _ []tool.Tool, _ ports.LLMOptions) (ports.LLMResponse, error) {
	if m.callIdx >= len(m.responses) {
		return ports.LLMResponse{Content: "default", FinishReason: ports.FinishStop}, nil
	}
	r := m.responses[m.callIdx]
	m.callIdx++
	return r, nil
}

func (m *testLLMClient) ModelLimits(_ string) ports.ModelLimits {
	return ports.ModelLimits{ContextWindow: 128_000, MaxOutput: 8_192}
}

func TestContextManager_Summarize(t *testing.T) {
	cm := NewContextManager(2, 5, 100_000)

	for i := 0; i < 5; i++ {
		cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "message"})
	}
	cm.AddArtifact("important artifact")

	llm := &testLLMClient{
		responses: []ports.LLMResponse{
			{Content: "summary of conversation", FinishReason: ports.FinishStop},
		},
	}

	err := cm.Summarize(context.Background(), llm)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	msgs := cm.GetMessages()
	// Should have summary + 2 recent = 3
	if len(msgs) != 3 {
		t.Errorf("expected 3 messages after summarization, got %d", len(msgs))
	}

	if msgs[0].Role != ports.RoleAssistant {
		t.Errorf("expected summary as assistant message, got role %s", msgs[0].Role)
	}
	if msgs[0].Content == "" {
		t.Error("expected non-empty summary")
	}
}

func TestContextManager_SummarizePreservesRecent(t *testing.T) {
	cm := NewContextManager(3, 4, 100_000)

	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "old1"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "old2"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent1"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent2"})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent3"})

	llm := &testLLMClient{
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
