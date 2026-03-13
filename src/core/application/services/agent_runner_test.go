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

func TestAgentRunner_TokenBudgetExceeded(t *testing.T) {
	llm := newMockLLM(
		mockLLMResponse{
			Resp: ports.LLMResponse{
				FinishReason: ports.FinishToolCalls,
				ToolCalls: []ports.LLMToolCall{
					{ID: "c1", Name: "t", Arguments: json.RawMessage(`{}`)},
				},
				Usage: ports.TokenUsage{TotalTokens: 600},
			},
		},
		mockLLMResponse{
			Resp: ports.LLMResponse{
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

	_, err := runner.Run(context.Background(), "sys", "user", nil, ports.LLMOptions{})
	if err == nil {
		t.Fatal("expected error for token budget, got nil")
	}
	if err != services.ErrTokenBudget {
		t.Errorf("expected ErrTokenBudget, got %v", err)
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
