package muttsu1

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

var (
	ErrMaxIterations   = errors.New("agent runner: max iterations exceeded")
	ErrTokenBudget     = errors.New("agent runner: token budget exceeded")
	ErrPhaseTimeout    = errors.New("agent runner: phase timeout exceeded")
	ErrStallSpinning   = errors.New("agent runner: stall detected (spinning)")
	ErrStallNoProgress = errors.New("agent runner: stall detected (no progress)")
	ErrAgentDone       = errors.New("agent runner: agent called done")
	ErrAgentReturned   = errors.New("agent runner: agent returned to author")
)

// softBudgetRatio is the fraction of the token budget at which the runner
// injects a wrap-up nudge, giving the LLM one last iteration to produce
// a final answer before the hard limit kicks in.
const softBudgetRatio = 0.80

type AgentRunner struct {
	llm    output.LLMClient
	tools  output.ToolProvider
	logger output.Logger
	config RunnerConfig
}

func NewAgentRunner(llm output.LLMClient, tools output.ToolProvider, logger output.Logger, config RunnerConfig) *AgentRunner {
	return &AgentRunner{
		llm:    llm,
		tools:  tools,
		logger: logger,
		config: config,
	}
}

// AgentStatus indicates how the agent loop terminated.
type AgentStatus int

const (
	AgentStatusNormal   AgentStatus = iota // Normal completion (LLM stopped)
	AgentStatusDone                        // Agent called "done" virtual tool
	AgentStatusReturned                    // Agent called "return_to_author" virtual tool
)

type AgentResult struct {
	Content    string
	TokensUsed ports.TokenUsage
	Status     AgentStatus
	Summary    string // Summary from "done" or reason from "return_to_author"
}

// VirtualTools returns the virtual tools that can be used by the agent to signal completion.
func VirtualTools() []tool.Tool {
	return []tool.Tool{
		{
			Name:        "done",
			Description: "Signal that the task is complete. Provide a summary of what was accomplished.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {
					"summary": {
						"type": "string",
						"description": "Summary of what was accomplished"
					}
				},
				"required": ["summary"]
			}`)),
		},
		{
			Name:        "return_to_author",
			Description: "Signal that the task needs clarification from the author and cannot be completed as-is.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {
					"reason": {
						"type": "string",
						"description": "Why the task needs to be returned to the author"
					}
				},
				"required": ["reason"]
			}`)),
		},
	}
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
	stallNudged := false
	var lastContent string

	// Initialize stall detector.
	stallDetector := NewStallDetector()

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

			// Check for virtual tools first.
			if tc.Name == "done" {
				var args struct{ Summary string }
				_ = json.Unmarshal(tc.Arguments, &args)
				ar.logger.Info("agent called done", ports.F("summary", args.Summary))
				cm.AddMessage(ports.LLMMessage{
					Role:       ports.RoleTool,
					ToolCallID: tc.ID,
					Content:    "Task marked as complete.",
				})
				return AgentResult{
					Content:    args.Summary,
					TokensUsed: totalUsage,
					Status:     AgentStatusDone,
					Summary:    args.Summary,
				}, nil
			}

			if tc.Name == "return_to_author" {
				var args struct{ Reason string }
				_ = json.Unmarshal(tc.Arguments, &args)
				ar.logger.Info("agent called return_to_author", ports.F("reason", args.Reason))
				cm.AddMessage(ports.LLMMessage{
					Role:       ports.RoleTool,
					ToolCallID: tc.ID,
					Content:    "Task returned to author.",
				})
				return AgentResult{
					Content:    args.Reason,
					TokensUsed: totalUsage,
					Status:     AgentStatusReturned,
					Summary:    args.Reason,
				}, nil
			}

			// Check for stall patterns before executing.
			stallType := stallDetector.RecordToolCall(tc)
			if stallType != StallNone {
				stats := stallDetector.GetStats()
				recoveryLevel := stallDetector.GetRecoveryLevel()

				ar.logger.Warn("stall detected",
					ports.F("stall_type", string(stallType)),
					ports.F("recovery_level", int(recoveryLevel)),
					ports.F("stall_count", stats["stall_count"]),
				)

				// Check if we should abort.
				if stallDetector.ShouldAbort() {
					ar.logger.Warn("stall recovery exhausted, returning partial result",
						ports.F("iterations", i+1),
						ports.F("stall_type", string(stallType)),
					)
					return AgentResult{
						Content:    lastContent,
						TokensUsed: totalUsage,
					}, nil
				}

				// Inject recovery nudge (only once per level to avoid flooding).
				if !stallNudged || recoveryLevel > RecoveryNudge {
					stallNudged = true
					cm.AddMessage(ports.LLMMessage{
						Role:    ports.RoleUser,
						Content: ar.buildStallRecoveryMessage(stallType, recoveryLevel),
					})
				}
			}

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

// buildStallRecoveryMessage generates a nudge message based on stall type and recovery level.
func (ar *AgentRunner) buildStallRecoveryMessage(stallType StallType, level RecoveryLevel) string {
	switch level {
	case RecoveryFinal:
		return `CRITICAL: This is your FINAL chance to provide output.

You have been stuck for too long. You MUST now:
1. STOP all tool calls
2. Provide your best answer with whatever information you have gathered
3. If you cannot complete the task, explain exactly what is blocking you

DO NOT make any more tool calls. Respond with your final output NOW.`

	case RecoveryInsistent:
		switch stallType {
		case StallSpinning:
			return `WARNING: You are STILL stuck in a loop. This is your second warning.

The same tool call will NOT produce different results. You MUST:
1. Try a completely different approach
2. Or provide your answer with what you have

You have ONE more chance before I will force a response.`
		case StallNoProgress:
			return `WARNING: You are STILL making no progress. This is your second warning.

You MUST take concrete action NOW:
1. Make an edit
2. Run a command
3. Or provide your final answer

You have ONE more chance before I will force a response.`
		}

	default: // RecoveryNudge
		switch stallType {
		case StallSpinning:
			return `ATTENTION: You appear to be stuck in a loop, repeating the same tool call multiple times.

This usually means one of:
1. The tool output isn't changing, so repeating won't help
2. You're waiting for something that won't happen
3. You need to try a different approach

STOP and reassess. Consider:
- Is there a different tool that could help?
- Should you try a different file or search pattern?
- Is it time to report what you've learned and ask for guidance?

If you cannot make progress, provide your best answer with what you know.`

		case StallNoProgress:
			return `ATTENTION: You have been working for several iterations without making observable progress.

You have not:
- Read any new files
- Made any edits
- Run any commands

This suggests you may be stuck. Consider:
- Are you overthinking the problem?
- Should you just try implementing something?
- Do you need to explore a different part of the codebase?

Take concrete action now or provide your final answer.`
		}
	}

	return "ATTENTION: Please reassess your approach and make progress."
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
