package services_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/core/application/services"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

func TestAgentRunner_FinalAnswerOnFirstCall(t *testing.T) {
	llm := newMockLLM(mockLLMResponse{
		Resp: ports.LLMResponse{
			Content:      "The answer is 42",
			FinishReason: ports.FinishStop,
			Usage:        ports.TokenUsage{TotalTokens: 100},
		},
	})
	tools := newMockToolProvider(nil, nil)
	logger := newMockLogger()

	runner := services.NewAgentRunner(llm, tools, logger, services.RunnerConfig{
		MaxIterations:  10,
		MaxToolRetries: 3,
		LLMTimeout:     10 * time.Second,
		ToolTimeout:    5 * time.Second,
		PhaseTimeout:   30 * time.Second,
		TokenBudget:    10_000,
	})

	result, err := runner.Run(context.Background(), "You are helpful", "What is 6*7?", nil, ports.LLMOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "The answer is 42" {
		t.Errorf("got content %q, want %q", result.Content, "The answer is 42")
	}
	if llm.CallCount() != 1 {
		t.Errorf("expected 1 LLM call, got %d", llm.CallCount())
	}
}

func TestAgentRunner_ToolCallLoop(t *testing.T) {
	llm := newMockLLM(
		// First response: request a tool call
		mockLLMResponse{
			Resp: ports.LLMResponse{
				Content:      "",
				FinishReason: ports.FinishToolCalls,
				ToolCalls: []ports.LLMToolCall{
					{ID: "call-1", Name: "read_file", Arguments: json.RawMessage(`{"path": "main.go"}`)},
				},
				Usage: ports.TokenUsage{TotalTokens: 50},
			},
		},
		// Second response: final answer after tool result
		mockLLMResponse{
			Resp: ports.LLMResponse{
				Content:      "File contains a main function",
				FinishReason: ports.FinishStop,
				Usage:        ports.TokenUsage{TotalTokens: 80},
			},
		},
	)

	tools := newMockToolProvider(
		[]tool.Tool{{Name: "read_file", Description: "Read a file"}},
		nil, // default: returns {Success: true, Output: "ok"}
	)
	logger := newMockLogger()

	runner := services.NewAgentRunner(llm, tools, logger, services.RunnerConfig{
		MaxIterations:  10,
		MaxToolRetries: 3,
		LLMTimeout:     10 * time.Second,
		ToolTimeout:    5 * time.Second,
		PhaseTimeout:   30 * time.Second,
		TokenBudget:    10_000,
	})

	result, err := runner.Run(context.Background(), "system", "user prompt", nil, ports.LLMOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "File contains a main function" {
		t.Errorf("got %q, want %q", result.Content, "File contains a main function")
	}
	if llm.CallCount() != 2 {
		t.Errorf("expected 2 LLM calls, got %d", llm.CallCount())
	}
	if tools.ExecCount() != 1 {
		t.Errorf("expected 1 tool execution, got %d", tools.ExecCount())
	}
}

func TestAgentRunner_MaxIterationsExceeded(t *testing.T) {
	// LLM always returns tool calls — runner should hit the iteration limit
	infiniteToolCalls := make([]mockLLMResponse, 5)
	for i := range infiniteToolCalls {
		infiniteToolCalls[i] = mockLLMResponse{
			Resp: ports.LLMResponse{
				FinishReason: ports.FinishToolCalls,
				ToolCalls: []ports.LLMToolCall{
					{ID: "call", Name: "read_file", Arguments: json.RawMessage(`{}`)},
				},
				Usage: ports.TokenUsage{TotalTokens: 10},
			},
		}
	}

	llm := newMockLLM(infiniteToolCalls...)
	tools := newMockToolProvider(nil, nil)
	logger := newMockLogger()

	runner := services.NewAgentRunner(llm, tools, logger, services.RunnerConfig{
		MaxIterations:  3,
		MaxToolRetries: 1,
		LLMTimeout:     10 * time.Second,
		ToolTimeout:    5 * time.Second,
		PhaseTimeout:   30 * time.Second,
		TokenBudget:    10_000,
	})

	_, err := runner.Run(context.Background(), "system", "user", nil, ports.LLMOptions{})
	if err == nil {
		t.Fatal("expected error for max iterations, got nil")
	}
	if err != services.ErrMaxIterations {
		t.Errorf("expected ErrMaxIterations, got %v", err)
	}
}

func TestAgentRunner_TokenBudgetGracefulReturn(t *testing.T) {
	llm := newMockLLM(
		mockLLMResponse{
			Resp: ports.LLMResponse{
				Content:      "partial findings so far",
				FinishReason: ports.FinishToolCalls,
				ToolCalls: []ports.LLMToolCall{
					{ID: "c1", Name: "t", Arguments: json.RawMessage(`{}`)},
				},
				Usage: ports.TokenUsage{TotalTokens: 600},
			},
		},
		mockLLMResponse{
			Resp: ports.LLMResponse{
				Content:      "more findings",
				FinishReason: ports.FinishToolCalls,
				ToolCalls: []ports.LLMToolCall{
					{ID: "c2", Name: "t", Arguments: json.RawMessage(`{}`)},
				},
				Usage: ports.TokenUsage{TotalTokens: 600},
			},
		},
	)

	tools := newMockToolProvider(nil, nil)
	logger := newMockLogger()

	runner := services.NewAgentRunner(llm, tools, logger, services.RunnerConfig{
		MaxIterations:  10,
		MaxToolRetries: 1,
		LLMTimeout:     10 * time.Second,
		ToolTimeout:    5 * time.Second,
		PhaseTimeout:   30 * time.Second,
		TokenBudget:    1000,
	})

	result, err := runner.Run(context.Background(), "sys", "user", nil, ports.LLMOptions{})
	if err != nil {
		t.Fatalf("expected graceful return, got error: %v", err)
	}
	if result.Content != "more findings" {
		t.Errorf("expected last content 'more findings', got %q", result.Content)
	}
	if result.TokensUsed.TotalTokens != 1200 {
		t.Errorf("expected 1200 total tokens, got %d", result.TokensUsed.TotalTokens)
	}
}

func TestAgentRunner_SoftBudgetNudge(t *testing.T) {
	llm := newMockLLM(
		// First call: uses 850 tokens out of 1000 budget (above 80% soft threshold)
		mockLLMResponse{
			Resp: ports.LLMResponse{
				Content:      "",
				FinishReason: ports.FinishToolCalls,
				ToolCalls: []ports.LLMToolCall{
					{ID: "c1", Name: "read_file", Arguments: json.RawMessage(`{}`)},
				},
				Usage: ports.TokenUsage{TotalTokens: 850},
			},
		},
		// Second call: agent wraps up with final answer
		mockLLMResponse{
			Resp: ports.LLMResponse{
				Content:      "final answer after nudge",
				FinishReason: ports.FinishStop,
				Usage:        ports.TokenUsage{TotalTokens: 100},
			},
		},
	)

	tools := newMockToolProvider(nil, nil)
	logger := newMockLogger()

	runner := services.NewAgentRunner(llm, tools, logger, services.RunnerConfig{
		MaxIterations:  10,
		MaxToolRetries: 1,
		LLMTimeout:     10 * time.Second,
		ToolTimeout:    5 * time.Second,
		PhaseTimeout:   30 * time.Second,
		TokenBudget:    1000,
	})

	result, err := runner.Run(context.Background(), "sys", "user", nil, ports.LLMOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "final answer after nudge" {
		t.Errorf("expected 'final answer after nudge', got %q", result.Content)
	}
}

func TestAgentRunner_MaxIterationsGracefulReturn(t *testing.T) {
	// LLM returns tool calls with content — runner should return partial content
	// instead of ErrMaxIterations when lastContent is available.
	responses := make([]mockLLMResponse, 5)
	for i := range responses {
		responses[i] = mockLLMResponse{
			Resp: ports.LLMResponse{
				Content:      "I found some relevant code",
				FinishReason: ports.FinishToolCalls,
				ToolCalls: []ports.LLMToolCall{
					{ID: "call", Name: "read_file", Arguments: json.RawMessage(`{}`)},
				},
				Usage: ports.TokenUsage{TotalTokens: 10},
			},
		}
	}

	llm := newMockLLM(responses...)
	tools := newMockToolProvider(nil, nil)
	logger := newMockLogger()

	runner := services.NewAgentRunner(llm, tools, logger, services.RunnerConfig{
		MaxIterations:  3,
		MaxToolRetries: 1,
		LLMTimeout:     10 * time.Second,
		ToolTimeout:    5 * time.Second,
		PhaseTimeout:   30 * time.Second,
		TokenBudget:    10_000,
	})

	result, err := runner.Run(context.Background(), "system", "user", nil, ports.LLMOptions{})
	if err != nil {
		t.Fatalf("expected graceful return with partial content, got error: %v", err)
	}
	if result.Content != "I found some relevant code" {
		t.Errorf("expected partial content, got %q", result.Content)
	}
}

func TestAgentRunner_NoToolCallsReturnsImmediately(t *testing.T) {
	llm := newMockLLM(mockLLMResponse{
		Resp: ports.LLMResponse{
			Content:      "done",
			ToolCalls:    nil,
			FinishReason: ports.FinishToolCalls, // says tool_calls but actually no tools
			Usage:        ports.TokenUsage{TotalTokens: 10},
		},
	})
	tools := newMockToolProvider(nil, nil)
	logger := newMockLogger()

	runner := services.NewAgentRunner(llm, tools, logger, services.RunnerConfig{
		MaxIterations: 10,
		LLMTimeout:    10 * time.Second,
		PhaseTimeout:  30 * time.Second,
		TokenBudget:   10_000,
	})

	result, err := runner.Run(context.Background(), "sys", "user", nil, ports.LLMOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "done" {
		t.Errorf("got %q, want %q", result.Content, "done")
	}
}
