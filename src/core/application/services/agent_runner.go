package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

var (
	ErrMaxIterations = errors.New("agent runner: max iterations exceeded")
	ErrTokenBudget   = errors.New("agent runner: token budget exceeded")
	ErrPhaseTimeout  = errors.New("agent runner: phase timeout exceeded")
)

type AgentRunner struct {
	llm    ports.LLMClient
	tools  ports.ToolProvider
	logger ports.Logger
	config RunnerConfig
}

func NewAgentRunner(llm ports.LLMClient, tools ports.ToolProvider, logger ports.Logger, config RunnerConfig) *AgentRunner {
	return &AgentRunner{
		llm:    llm,
		tools:  tools,
		logger: logger,
		config: config,
	}
}

type AgentResult struct {
	Content    string
	TokensUsed ports.TokenUsage
}

// Run executes the agentic ReAct loop: send prompt to LLM, execute tool calls,
// feed results back, repeat until a final answer or limits are hit.
func (ar *AgentRunner) Run(ctx context.Context, systemPrompt, userPrompt string, availableTools []tool.Tool, opts ports.LLMOptions) (AgentResult, error) {
	ctx, cancel := context.WithTimeout(ctx, ar.config.PhaseTimeout)
	defer cancel()

	cm := NewContextManager(10, 50, ar.config.TokenBudget)
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleSystem, Content: systemPrompt})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: userPrompt})

	var totalUsage ports.TokenUsage

	for i := 0; i < ar.config.MaxIterations; i++ {
		if err := ctx.Err(); err != nil {
			return AgentResult{}, ErrPhaseTimeout
		}

		if cm.ShouldSummarize() {
			if err := cm.Summarize(ctx, ar.llm); err != nil {
				ar.logger.Warn("context summarization failed", ports.F("error", err.Error()))
			}
		}

		llmCtx, llmCancel := context.WithTimeout(ctx, ar.config.LLMTimeout)
		resp, err := ar.llm.SendMessage(llmCtx, cm.GetMessages(), availableTools, opts)
		llmCancel()
		if err != nil {
			return AgentResult{}, fmt.Errorf("agent runner: llm call failed at iteration %d: %w", i, err)
		}

		totalUsage.PromptTokens += resp.Usage.PromptTokens
		totalUsage.CompletionTokens += resp.Usage.CompletionTokens
		totalUsage.TotalTokens += resp.Usage.TotalTokens

		if int64(totalUsage.TotalTokens) > ar.config.TokenBudget {
			return AgentResult{}, ErrTokenBudget
		}

		if resp.FinishReason == ports.FinishStop || len(resp.ToolCalls) == 0 {
			ar.logger.Info("agent runner completed",
				ports.F("iterations", i+1),
				ports.F("total_tokens", totalUsage.TotalTokens),
			)
			return AgentResult{
				Content:    resp.Content,
				TokensUsed: totalUsage,
			}, nil
		}

		cm.AddMessage(ports.LLMMessage{
			Role:      ports.RoleAssistant,
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		})

		for _, tc := range resp.ToolCalls {
			toolResult, toolErr := ar.executeToolWithRetry(ctx, tc)
			if toolErr != nil {
				cm.AddMessage(ports.LLMMessage{
					Role:       ports.RoleTool,
					Content:    fmt.Sprintf("Error: %s", toolErr.Error()),
					ToolCallID: tc.ID,
				})
				continue
			}

			content := toolResult.Output
			if !toolResult.Success {
				content = fmt.Sprintf("Tool error: %s", toolResult.Error)
			}
			cm.AddMessage(ports.LLMMessage{
				Role:       ports.RoleTool,
				Content:    content,
				ToolCallID: tc.ID,
			})
		}
	}

	return AgentResult{}, ErrMaxIterations
}

func (ar *AgentRunner) executeToolWithRetry(ctx context.Context, tc ports.LLMToolCall) (ports.ToolResult, error) {
	var lastErr error
	for attempt := 0; attempt <= ar.config.MaxToolRetries; attempt++ {
		toolCtx, toolCancel := context.WithTimeout(ctx, ar.config.ToolTimeout)
		result, err := ar.tools.Execute(toolCtx, tc.Name, tc.Arguments)
		toolCancel()

		if err == nil {
			return result, nil
		}

		lastErr = err
		ar.logger.Warn("tool execution failed, retrying",
			ports.F("tool", tc.Name),
			ports.F("attempt", attempt+1),
			ports.F("error", err.Error()),
		)

		select {
		case <-ctx.Done():
			return ports.ToolResult{}, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 500 * time.Millisecond):
		}
	}

	return ports.ToolResult{}, fmt.Errorf("tool %s failed after %d retries: %w", tc.Name, ar.config.MaxToolRetries, lastErr)
}
