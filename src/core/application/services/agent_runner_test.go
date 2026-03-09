package services

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

// --- Mock implementations ---

type mockLLMClient struct {
	responses []ports.LLMResponse
	callCount int
	calls     [][]ports.LLMMessage
}

func (m *mockLLMClient) SendMessage(_ context.Context, messages []ports.LLMMessage, _ []tool.Tool, _ ports.LLMOptions) (ports.LLMResponse, error) {
	m.calls = append(m.calls, messages)
	if m.callCount >= len(m.responses) {
		return ports.LLMResponse{}, errors.New("no more responses")
	}
	resp := m.responses[m.callCount]
	m.callCount++
	return resp, nil
}

type mockToolProvider struct {
	results map[string]ports.ToolResult
	tools   []tool.Tool
	calls   []string
}

func (m *mockToolProvider) Execute(_ context.Context, toolName string, _ json.RawMessage) (ports.ToolResult, error) {
	m.calls = append(m.calls, toolName)
	if r, ok := m.results[toolName]; ok {
		return r, nil
	}
	return ports.ToolResult{Success: true, Output: "ok"}, nil
}

func (m *mockToolProvider) ListTools() []tool.Tool {
	return m.tools
}

type mockLogger struct{}

func (m *mockLogger) Debug(_ string, _ ...ports.Field) {}
func (m *mockLogger) Info(_ string, _ ...ports.Field)  {}
func (m *mockLogger) Warn(_ string, _ ...ports.Field)  {}
func (m *mockLogger) Error(_ string, _ ...ports.Field) {}
func (m *mockLogger) WithJob(_ string) ports.Logger    { return m }
func (m *mockLogger) WithPhase(_ job.Phase) ports.Logger { return m }

var testModels = map[agent.ModelTier]string{
	agent.TierLight:  "light-model",
	agent.TierMedium: "medium-model",
	agent.TierHeavy:  "heavy-model",
}

func testConfig() RunnerConfig {
	return RunnerConfig{
		MaxIterations:  10,
		MaxToolRetries: 2,
		LLMTimeout:     5 * time.Second,
		ToolTimeout:    5 * time.Second,
		PhaseTimeout:   30 * time.Second,
		TokenBudget:    100_000,
	}
}

// --- Tests ---

func TestAgentRunner_HappyPath(t *testing.T) {
	llm := &mockLLMClient{
		responses: []ports.LLMResponse{
			{Content: "final answer", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 100}},
		},
	}

	runner := NewAgentRunner(llm, &mockToolProvider{}, &mockLogger{}, testConfig(), testModels)

	result, err := runner.Run(context.Background(), "system", "user", nil, agent.TierLight)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "final answer" {
		t.Errorf("expected 'final answer', got %q", result.Content)
	}
	if result.TokensUsed != 100 {
		t.Errorf("expected 100 tokens, got %d", result.TokensUsed)
	}
}

func TestAgentRunner_ToolCallLoop(t *testing.T) {
	llm := &mockLLMClient{
		responses: []ports.LLMResponse{
			{
				FinishReason: ports.FinishToolCalls,
				ToolCalls: []ports.LLMToolCall{
					{ID: "tc1", Name: "read_file", Arguments: json.RawMessage(`{"path":"main.go"}`)},
				},
				Usage: ports.TokenUsage{TotalTokens: 50},
			},
			{
				Content:      "done",
				FinishReason: ports.FinishStop,
				Usage:        ports.TokenUsage{TotalTokens: 30},
			},
		},
	}

	tools := &mockToolProvider{
		results: map[string]ports.ToolResult{
			"read_file": {Success: true, Output: "package main"},
		},
	}

	runner := NewAgentRunner(llm, tools, &mockLogger{}, testConfig(), testModels)

	result, err := runner.Run(context.Background(), "system", "user", nil, agent.TierLight)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "done" {
		t.Errorf("expected 'done', got %q", result.Content)
	}
	if result.TokensUsed != 80 {
		t.Errorf("expected 80 tokens, got %d", result.TokensUsed)
	}
	if len(tools.calls) != 1 || tools.calls[0] != "read_file" {
		t.Errorf("expected one tool call to read_file, got %v", tools.calls)
	}
}

func TestAgentRunner_MaxIterations(t *testing.T) {
	// LLM always returns tool calls, never a final answer
	responses := make([]ports.LLMResponse, 15)
	for i := range responses {
		responses[i] = ports.LLMResponse{
			FinishReason: ports.FinishToolCalls,
			ToolCalls: []ports.LLMToolCall{
				{ID: "tc", Name: "read_file", Arguments: json.RawMessage(`{}`)},
			},
			Usage: ports.TokenUsage{TotalTokens: 10},
		}
	}

	config := testConfig()
	config.MaxIterations = 3

	runner := NewAgentRunner(&mockLLMClient{responses: responses}, &mockToolProvider{}, &mockLogger{}, config, testModels)

	_, err := runner.Run(context.Background(), "system", "user", nil, agent.TierLight)
	if !errors.Is(err, ErrMaxIterations) {
		t.Errorf("expected ErrMaxIterations, got %v", err)
	}
}

func TestAgentRunner_TokenBudget(t *testing.T) {
	config := testConfig()
	config.TokenBudget = 100

	llm := &mockLLMClient{
		responses: []ports.LLMResponse{
			{
				FinishReason: ports.FinishToolCalls,
				ToolCalls: []ports.LLMToolCall{
					{ID: "tc", Name: "read_file", Arguments: json.RawMessage(`{}`)},
				},
				Usage: ports.TokenUsage{TotalTokens: 60},
			},
			{
				Content:      "done",
				FinishReason: ports.FinishStop,
				Usage:        ports.TokenUsage{TotalTokens: 60},
			},
		},
	}

	runner := NewAgentRunner(llm, &mockToolProvider{}, &mockLogger{}, config, testModels)

	_, err := runner.Run(context.Background(), "system", "user", nil, agent.TierLight)
	if !errors.Is(err, ErrTokenBudget) {
		t.Errorf("expected ErrTokenBudget, got %v", err)
	}
}

func TestAgentRunner_ToolFailureRetry(t *testing.T) {
	llm := &mockLLMClient{
		responses: []ports.LLMResponse{
			{
				FinishReason: ports.FinishToolCalls,
				ToolCalls: []ports.LLMToolCall{
					{ID: "tc1", Name: "bad_tool", Arguments: json.RawMessage(`{}`)},
				},
				Usage: ports.TokenUsage{TotalTokens: 10},
			},
			{
				Content:      "recovered",
				FinishReason: ports.FinishStop,
				Usage:        ports.TokenUsage{TotalTokens: 10},
			},
		},
	}

	tools := &mockToolProvider{
		results: map[string]ports.ToolResult{
			"bad_tool": {Success: false, Error: "tool broke"},
		},
	}

	runner := NewAgentRunner(llm, tools, &mockLogger{}, testConfig(), testModels)

	result, err := runner.Run(context.Background(), "system", "user", nil, agent.TierLight)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "recovered" {
		t.Errorf("expected 'recovered', got %q", result.Content)
	}
}

func TestAgentRunner_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	runner := NewAgentRunner(&mockLLMClient{}, &mockToolProvider{}, &mockLogger{}, testConfig(), testModels)

	_, err := runner.Run(ctx, "system", "user", nil, agent.TierLight)
	if !errors.Is(err, ErrPhaseTimeout) {
		t.Errorf("expected ErrPhaseTimeout, got %v", err)
	}
}
