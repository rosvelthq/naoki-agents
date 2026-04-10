package hatsu1

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

const softBudgetRatio = 0.8

type failureKey struct {
	name string
	args string
}

func (e *Engine) runLoop(
	ctx context.Context,
	log output.Logger,
	systemPrompt string,
	allTools []tool.Tool,
	toolProvider output.ToolProvider,
) (job.Status, int64, error) {
	messages := []ports.LLMMessage{
		{Role: ports.RoleSystem, Content: systemPrompt},
	}

	var totalTokens int64
	consecutiveFailures := make(map[failureKey]int)

	for i := range e.config.MaxIterations {
		if err := ctx.Err(); err != nil {
			log.Warn("context cancelled", ports.F("iteration", i), ports.F("error", err.Error()))
			return job.StatusFailed, totalTokens, fmt.Errorf("context cancelled: %w", err)
		}

		// Inject nudges if approaching limits.
		if nudge := e.budgetNudge(i, totalTokens); nudge != "" {
			messages = append(messages, ports.LLMMessage{Role: ports.RoleUser, Content: nudge})
		}

		llmCtx := ctx
		if e.config.LLMTimeout > 0 {
			var cancel context.CancelFunc
			llmCtx, cancel = context.WithTimeout(ctx, e.config.LLMTimeout)
			defer cancel()
		}

		resp, err := e.llm.SendMessage(llmCtx, messages, allTools, ports.LLMOptions{
			Model: e.config.Model,
		})
		if err != nil {
			log.Error("LLM call failed", ports.F("iteration", i), ports.F("error", err.Error()))
			return job.StatusFailed, totalTokens, fmt.Errorf("LLM call failed at iteration %d: %w", i, err)
		}

		totalTokens += int64(resp.Usage.TotalTokens)

		log.Debug("LLM response",
			ports.F("iteration", i),
			ports.F("finish_reason", string(resp.FinishReason)),
			ports.F("tool_calls", len(resp.ToolCalls)),
			ports.F("tokens_this_call", resp.Usage.TotalTokens),
			ports.F("tokens_total", totalTokens),
		)

		// No tool calls — treat as implicit done if finish reason is stop.
		if len(resp.ToolCalls) == 0 {
			messages = append(messages, ports.LLMMessage{
				Role:    ports.RoleAssistant,
				Content: resp.Content,
			})
			if resp.FinishReason == ports.FinishStop {
				log.Info("implicit done (no tool calls, finish=stop)", ports.F("iteration", i))
				return job.StatusCompleted, totalTokens, nil
			}
			continue
		}

		// Append assistant message with tool calls.
		messages = append(messages, ports.LLMMessage{
			Role:      ports.RoleAssistant,
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		})

		// Process each tool call.
		for _, tc := range resp.ToolCalls {
			// Check virtual tools first.
			if tc.Name == "done" {
				var args struct{ Summary string }
				_ = json.Unmarshal(tc.Arguments, &args)
				log.Info("agent called done", ports.F("summary", args.Summary))
				messages = append(messages, ports.LLMMessage{
					Role:       ports.RoleTool,
					ToolCallID: tc.ID,
					Content:    "Task marked as complete.",
				})
				return job.StatusCompleted, totalTokens, nil
			}

			if tc.Name == "return_to_author" {
				var args struct{ Reason string }
				_ = json.Unmarshal(tc.Arguments, &args)
				log.Info("agent called return_to_author", ports.F("reason", args.Reason))
				messages = append(messages, ports.LLMMessage{
					Role:       ports.RoleTool,
					ToolCallID: tc.ID,
					Content:    "Task returned to author.",
				})
				return job.StatusReturned, totalTokens, ports.ErrIssueReturned
			}

			// Execute regular tool.
			result := e.executeTool(ctx, log, toolProvider, tc, consecutiveFailures)
			if result.abort {
				log.Warn("aborting due to repeated tool failures",
					ports.F("tool", tc.Name),
					ports.F("iteration", i),
				)
				return job.StatusFailed, totalTokens, fmt.Errorf("tool %q failed %d consecutive times", tc.Name, e.config.MaxToolRetries)
			}

			messages = append(messages, ports.LLMMessage{
				Role:       ports.RoleTool,
				ToolCallID: tc.ID,
				Content:    result.content,
			})
		}
	}

	log.Warn("max iterations reached", ports.F("max", e.config.MaxIterations))
	return job.StatusFailed, totalTokens, fmt.Errorf("max iterations (%d) reached", e.config.MaxIterations)
}

type toolExecResult struct {
	content string
	abort   bool
}

func (e *Engine) executeTool(
	ctx context.Context,
	log output.Logger,
	provider output.ToolProvider,
	tc ports.LLMToolCall,
	failures map[failureKey]int,
) toolExecResult {
	toolCtx := ctx
	if e.config.ToolTimeout > 0 {
		var cancel context.CancelFunc
		toolCtx, cancel = context.WithTimeout(ctx, e.config.ToolTimeout)
		defer cancel()
	}

	result, err := provider.Execute(toolCtx, tc.Name, tc.Arguments)

	key := failureKey{name: tc.Name, args: string(tc.Arguments)}

	if err != nil || !result.Success {
		failures[key]++
		errMsg := result.Error
		if err != nil {
			errMsg = err.Error()
		}
		log.Warn("tool execution failed",
			ports.F("tool", tc.Name),
			ports.F("error", errMsg),
			ports.F("consecutive_failures", failures[key]),
		)
		if failures[key] >= e.config.MaxToolRetries {
			return toolExecResult{content: fmt.Sprintf("Error: %s (max retries exceeded)", errMsg), abort: true}
		}
		return toolExecResult{content: fmt.Sprintf("Error: %s", errMsg)}
	}

	// Reset failure counter on success.
	delete(failures, key)

	return toolExecResult{content: result.Output}
}

func (e *Engine) budgetNudge(iteration int, tokensUsed int64) string {
	// Iteration nudge: 2 before max.
	if iteration == e.config.MaxIterations-2 {
		return "You are approaching the maximum number of iterations. Please wrap up your work and call the 'done' tool soon."
	}

	// Token budget nudge at 80%.
	if e.config.TokenBudget > 0 {
		threshold := int64(float64(e.config.TokenBudget) * softBudgetRatio)
		if tokensUsed >= threshold && tokensUsed-int64(tokensUsed/10) < threshold {
			return "You are approaching the token budget limit. Please wrap up your work and call the 'done' tool soon."
		}
	}

	return ""
}
