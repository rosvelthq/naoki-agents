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

// softBudgetRatio is the fraction of the token budget at which the runner
// injects a wrap-up nudge, giving the LLM one last iteration to produce
// a final answer before the hard limit kicks in.
const softBudgetRatio = 0.80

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
	softBudget := int64(float64(ar.config.TokenBudget) * softBudgetRatio)
	softBudgetNudged := false
	iterationNudged := false
	var lastContent string

	ar.logger.Info("agent runner starting",
		ports.F("max_iterations", ar.config.MaxIterations),
		ports.F("tools_count", len(availableTools)),
		ports.F("llm_timeout", ar.config.LLMTimeout.String()),
		ports.F("phase_timeout", ar.config.PhaseTimeout.String()),
	)

	for i := 0; i < ar.config.MaxIterations; i++ {
		if err := ctx.Err(); err != nil {
			return AgentResult{}, ErrPhaseTimeout
		}

		if cm.ShouldSummarize() {
			if err := cm.Summarize(ctx, ar.llm); err != nil {
				ar.logger.Warn("context summarization failed", ports.F("error", err.Error()))
			}
		}

		ar.logger.Info("sending LLM request",
			ports.F("iteration", i+1),
			ports.F("message_count", len(cm.GetMessages())),
		)

		llmCtx, llmCancel := context.WithTimeout(ctx, ar.config.LLMTimeout)
		resp, err := ar.llm.SendMessage(llmCtx, cm.GetMessages(), availableTools, opts)
		llmCancel()
		if err != nil {
			return AgentResult{}, fmt.Errorf("agent runner: llm call failed at iteration %d: %w", i, err)
		}

		ar.logger.Info("LLM response received",
			ports.F("iteration", i+1),
			ports.F("finish_reason", string(resp.FinishReason)),
			ports.F("tool_calls", len(resp.ToolCalls)),
			ports.F("tokens", resp.Usage.TotalTokens),
		)

		totalUsage.PromptTokens += resp.Usage.PromptTokens
		totalUsage.CompletionTokens += resp.Usage.CompletionTokens
		totalUsage.TotalTokens += resp.Usage.TotalTokens

		if resp.Content != "" {
			lastContent = resp.Content
		}

		// Hard budget: return the best content we have instead of failing.
		if int64(totalUsage.TotalTokens) > ar.config.TokenBudget {
			ar.logger.Warn("token budget exceeded, returning partial result",
				ports.F("tokens_used", totalUsage.TotalTokens),
				ports.F("budget", ar.config.TokenBudget),
				ports.F("iteration", i+1),
			)
			return AgentResult{
				Content:    lastContent,
				TokensUsed: totalUsage,
			}, nil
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

		// Soft budget: nudge the agent to wrap up on the next iteration.
		if !softBudgetNudged && int64(totalUsage.TotalTokens) > softBudget {
			softBudgetNudged = true
			ar.logger.Info("approaching token budget, requesting wrap-up",
				ports.F("tokens_used", totalUsage.TotalTokens),
				ports.F("soft_budget", softBudget),
			)
			cm.AddMessage(ports.LLMMessage{
				Role: ports.RoleUser,
				Content: "You are approaching your token budget. " +
					"Please wrap up your work and provide your final answer now. " +
					"Do not make any more tool calls unless absolutely critical.",
			})
		}

		// Iteration nudge: warn the agent 2 iterations before the limit.
		if !iterationNudged && i >= ar.config.MaxIterations-2 {
			iterationNudged = true
			ar.logger.Info("approaching max iterations, requesting wrap-up",
				ports.F("iteration", i+1),
				ports.F("max_iterations", ar.config.MaxIterations),
			)
			cm.AddMessage(ports.LLMMessage{
				Role: ports.RoleUser,
				Content: "You are running out of iterations. " +
					"You MUST provide your final answer on the next response. " +
					"Do NOT make any more tool calls. Respond with your final output now.",
			})
		}

		cm.AddMessage(ports.LLMMessage{
			Role:             ports.RoleAssistant,
			Content:          resp.Content,
			ToolCalls:        resp.ToolCalls,
			ReasoningContent: resp.ReasoningContent,
		})

		for _, tc := range resp.ToolCalls {
			ar.logger.Info("executing tool", ports.F("tool", tc.Name), ports.F("iteration", i+1))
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

	// Max iterations reached: return best content we have instead of failing.
	// This mirrors the token budget exceeded handling above.
	if lastContent != "" {
		ar.logger.Warn("max iterations reached, returning partial result",
			ports.F("iterations", ar.config.MaxIterations),
			ports.F("total_tokens", totalUsage.TotalTokens),
		)
		return AgentResult{
			Content:    lastContent,
			TokensUsed: totalUsage,
		}, nil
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
