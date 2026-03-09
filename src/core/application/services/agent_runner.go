package services

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

var (
	ErrMaxIterations = errors.New("max iterations exceeded")
	ErrTokenBudget   = errors.New("token budget exceeded")
	ErrPhaseTimeout  = errors.New("phase timeout exceeded")
)

// RunResult holds the output of an agent runner execution.
type RunResult struct {
	Content    string
	TokensUsed int64
}

// AgentRunner implements the core ReAct loop: send prompts to the LLM,
// execute tool calls, and feed results back until a final answer is produced.
type AgentRunner struct {
	llm    ports.LLMClient
	tools  ports.ToolProvider
	logger ports.Logger
	config RunnerConfig
	models map[agent.ModelTier]string
}

// NewAgentRunner creates a new AgentRunner.
func NewAgentRunner(
	llm ports.LLMClient,
	tools ports.ToolProvider,
	logger ports.Logger,
	config RunnerConfig,
	models map[agent.ModelTier]string,
) *AgentRunner {
	return &AgentRunner{
		llm:    llm,
		tools:  tools,
		logger: logger,
		config: config,
		models: models,
	}
}

// Run executes the agentic loop until the LLM returns a final answer or limits are hit.
func (ar *AgentRunner) Run(
	ctx context.Context,
	systemPrompt string,
	userPrompt string,
	tools []tool.Tool,
	modelTier agent.ModelTier,
) (RunResult, error) {
	// Create a phase-timeout context
	ctx, cancel := context.WithTimeout(ctx, ar.config.PhaseTimeout)
	defer cancel()

	cm := NewContextManager(6, 20)

	// Build initial messages
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleSystem, Content: systemPrompt})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: userPrompt})

	model := ar.models[modelTier]
	opts := ports.LLMOptions{Model: model}

	var totalTokens int64
	consecutiveToolFailures := make(map[string]int) // tool name → failure count

	for iteration := 0; iteration < ar.config.MaxIterations; iteration++ {
		// Check context cancellation
		if err := ctx.Err(); err != nil {
			return RunResult{TokensUsed: totalTokens}, ErrPhaseTimeout
		}

		// Send to LLM with per-call timeout
		llmCtx, llmCancel := context.WithTimeout(ctx, ar.config.LLMTimeout)
		resp, err := ar.llm.SendMessage(llmCtx, cm.GetMessages(), tools, opts)
		llmCancel()
		if err != nil {
			return RunResult{TokensUsed: totalTokens}, fmt.Errorf("llm call: %w", err)
		}

		totalTokens += int64(resp.Usage.TotalTokens)

		// Check token budget
		if ar.config.TokenBudget > 0 && totalTokens > ar.config.TokenBudget {
			return RunResult{TokensUsed: totalTokens}, ErrTokenBudget
		}

		// If the response has tool calls, execute them
		if resp.FinishReason == ports.FinishToolCalls && len(resp.ToolCalls) > 0 {
			// Add assistant message with tool calls to history
			cm.AddMessage(ports.LLMMessage{
				Role:      ports.RoleAssistant,
				Content:   resp.Content,
				ToolCalls: resp.ToolCalls,
			})

			for _, tc := range resp.ToolCalls {
				// Execute tool with timeout
				toolCtx, toolCancel := context.WithTimeout(ctx, ar.config.ToolTimeout)
				result, execErr := ar.tools.Execute(toolCtx, tc.Name, tc.Arguments)
				toolCancel()

				if execErr != nil {
					consecutiveToolFailures[tc.Name]++
					if consecutiveToolFailures[tc.Name] > ar.config.MaxToolRetries {
						return RunResult{TokensUsed: totalTokens},
							fmt.Errorf("tool %s exceeded max retries: %w", tc.Name, execErr)
					}
					// Feed error back to LLM
					cm.AddMessage(ports.LLMMessage{
						Role:       ports.RoleTool,
						Content:    fmt.Sprintf("Error executing tool: %s", execErr.Error()),
						ToolCallID: tc.ID,
					})
					continue
				}

				if !result.Success {
					consecutiveToolFailures[tc.Name]++
					if consecutiveToolFailures[tc.Name] > ar.config.MaxToolRetries {
						return RunResult{TokensUsed: totalTokens},
							fmt.Errorf("tool %s failed after max retries: %s", tc.Name, result.Error)
					}
					cm.AddMessage(ports.LLMMessage{
						Role:       ports.RoleTool,
						Content:    fmt.Sprintf("Tool error: %s", result.Error),
						ToolCallID: tc.ID,
					})
					continue
				}

				// Success — reset failure counter
				delete(consecutiveToolFailures, tc.Name)
				cm.AddMessage(ports.LLMMessage{
					Role:       ports.RoleTool,
					Content:    result.Output,
					ToolCallID: tc.ID,
				})
			}

			// Check if context should be summarized
			if cm.ShouldSummarize() {
				if err := cm.Summarize(ctx, ar.llm); err != nil {
					ar.logger.Warn("context summarization failed", ports.F("error", err.Error()))
				}
			}

			continue
		}

		// Final answer (stop or any non-tool-call finish)
		return RunResult{
			Content:    resp.Content,
			TokensUsed: totalTokens,
		}, nil
	}

	return RunResult{TokensUsed: totalTokens}, ErrMaxIterations
}
