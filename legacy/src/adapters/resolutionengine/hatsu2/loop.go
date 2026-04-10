package hatsu2

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// failureKey tracks consecutive failures for a specific tool+args pair.
type failureKey struct {
	name string
	args string
}

// toolExecResult holds the output of a single tool invocation.
type toolExecResult struct {
	callID  string
	content string
	abort   bool
}

// loopState holds mutable state for a single runLoop invocation.
type loopState struct {
	cm          output.ContextManager
	allTools    []tool.Tool
	provider    output.ToolProvider
	failures    map[failureKey]int
	stall       *stallDetector
	tokenBudget int64
	totalTokens int64
	nudgeFired  bool
}

// runLoop is the core agentic loop. It runs until:
//   - the LLM returns no tool calls (natural completion)
//   - a virtual tool (done / return_to_author) is called
//   - the token budget is exhausted
//   - the overall context deadline fires
//   - the stall detector aborts
//
// There is no iteration cap. The LLM decides when it's done.
func (e *Engine) runLoop(ctx context.Context, log output.Logger, state *loopState) (job.Status, int64, error) {
	iteration := 0
	for {
		iteration++

		// Guard: context cancelled or timed out.
		if err := ctx.Err(); err != nil {
			log.Warn("context cancelled", ports.F("iteration", iteration), ports.F("error", err.Error()))
			return job.StatusFailed, state.totalTokens, fmt.Errorf("context cancelled: %w", err)
		}

		// Guard: token budget exhausted.
		// Use the context manager's current window estimate (what the API
		// actually processed last call), NOT the cumulative totalTokens
		// which double-counts input tokens resent every call.
		windowTokens := state.cm.TokensUsed()
		if state.tokenBudget > 0 && windowTokens >= state.tokenBudget {
			log.Warn("token budget exhausted",
				ports.F("tokens_used", windowTokens),
				ports.F("budget", state.tokenBudget),
			)
			return job.StatusFailed, state.totalTokens, fmt.Errorf("token budget exhausted (%d/%d)", windowTokens, state.tokenBudget)
		}

		// Inject budget nudge when approaching limits (based on current window).
		if nudge := e.buildNudge(state); nudge != "" {
			state.cm.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: nudge})
		}

		// Call LLM with retry.
		resp, err := e.callLLMWithRetry(ctx, log, state)
		if err != nil {
			log.Error("LLM call failed", ports.F("iteration", iteration), ports.F("error", err.Error()))
			return job.StatusFailed, state.totalTokens, fmt.Errorf("LLM failed at iteration %d: %w", iteration, err)
		}

		state.totalTokens += int64(resp.Usage.TotalTokens)
		// RecordUsage expects the current conversation window size (what the
		// API actually processed), not the lifetime cumulative spend. The
		// API's TotalTokens for this single call already reflects the full
		// prompt + completion, i.e. the current window size.
		state.cm.RecordUsage(ports.TokenUsage{TotalTokens: resp.Usage.TotalTokens})

		log.Debug("LLM response",
			ports.F("iteration", iteration),
			ports.F("finish_reason", string(resp.FinishReason)),
			ports.F("tool_calls", len(resp.ToolCalls)),
			ports.F("tokens_window", state.cm.TokensUsed()),
			ports.F("tokens_cumulative", state.totalTokens),
		)

		for _, tc := range resp.ToolCalls {
			log.Debug("tool call",
				ports.F("iteration", iteration),
				ports.F("tool", tc.Name),
				ports.F("args", string(tc.Arguments)),
			)
		}

		// A stop response without tool calls completes the job.
		if len(resp.ToolCalls) == 0 {
			state.cm.AddMessage(ports.LLMMessage{
				Role:    ports.RoleAssistant,
				Content: resp.Content,
			})
			if resp.FinishReason == ports.FinishStop {
				log.Info("implicit done (no tool calls, finish=stop)", ports.F("iteration", iteration))
				return job.StatusCompleted, state.totalTokens, nil
			}
			// FinishLength or other — continue, the LLM may have more to say.
			continue
		}

		// Append assistant message with tool calls.
		state.cm.AddMessage(ports.LLMMessage{
			Role:      ports.RoleAssistant,
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		})

		// Check virtual tools (done / return_to_author).
		for _, tc := range resp.ToolCalls {
			if tc.Name == "done" {
				var args struct{ Summary string }
				_ = json.Unmarshal(tc.Arguments, &args)
				log.Info("agent called done", ports.F("summary", args.Summary))
				state.cm.AddMessage(ports.LLMMessage{
					Role: ports.RoleTool, ToolCallID: tc.ID, Content: "Task marked as complete.",
				})
				return job.StatusCompleted, state.totalTokens, nil
			}
			if tc.Name == "return_to_author" {
				var args struct{ Reason string }
				_ = json.Unmarshal(tc.Arguments, &args)
				log.Info("agent called return_to_author", ports.F("reason", args.Reason))
				state.cm.AddMessage(ports.LLMMessage{
					Role: ports.RoleTool, ToolCallID: tc.ID, Content: "Task returned to author.",
				})
				return job.StatusReturned, state.totalTokens, ports.ErrIssueReturned
			}
		}

		// Check abort signal between LLM response and tool execution.
		if err := ctx.Err(); err != nil {
			log.Warn("aborted before tool execution", ports.F("iteration", iteration))
			return job.StatusFailed, state.totalTokens, fmt.Errorf("aborted: %w", err)
		}

		// Filter virtual calls, execute the rest.
		regularCalls := filterRegularCalls(resp.ToolCalls)

		// Execute batch (concurrent for read-only, serial otherwise).
		results := e.executeBatch(ctx, regularCalls, state.allTools, state.provider, state.failures)

		// Check for abort after tool execution.
		if err := ctx.Err(); err != nil {
			log.Warn("aborted after tool execution", ports.F("iteration", iteration))
			return job.StatusFailed, state.totalTokens, fmt.Errorf("aborted: %w", err)
		}

		// Check for tool failure abort.
		for _, r := range results {
			if r.abort {
				log.Warn("aborting due to repeated tool failures", ports.F("iteration", iteration))
				state.cm.AddToolResult(ports.LLMMessage{
					Role: ports.RoleTool, ToolCallID: r.callID, Content: r.content,
				})
				return job.StatusFailed, state.totalTokens, fmt.Errorf("tool failed %d consecutive times", e.config.MaxToolRetries)
			}
		}

		// Append tool results.
		for _, r := range results {
			state.cm.AddToolResult(ports.LLMMessage{
				Role: ports.RoleTool, ToolCallID: r.callID, Content: r.content,
			})
		}

		// Stall detection.
		if st := state.stall.Record(regularCalls); st != StallNone {
			if state.stall.ShouldAbort() {
				log.Warn("stall abort", ports.F("iteration", iteration))
				return job.StatusFailed, state.totalTokens, fmt.Errorf("agent stalled: repeated unproductive actions")
			}
			state.cm.AddMessage(ports.LLMMessage{
				Role: ports.RoleUser, Content: state.stall.NudgeMessage(),
			})
		}

		// Compaction check.
		if state.cm.ShouldCompact() {
			if err := state.cm.Compact(ctx); err != nil {
				log.Warn("compaction failed", ports.F("error", err.Error()))
			} else {
				log.Info("conversation compacted",
					ports.F("compaction_count", state.cm.CompactionCount()),
					ports.F("tokens_estimate", state.cm.TokensUsed()),
				)
			}
		}
	}
}

func filterRegularCalls(calls []ports.LLMToolCall) []ports.LLMToolCall {
	var regular []ports.LLMToolCall
	for _, tc := range calls {
		if tc.Name != "done" && tc.Name != "return_to_author" {
			regular = append(regular, tc)
		}
	}
	return regular
}

// buildNudge generates a budget warning when approaching the token limit.
// It fires once when crossing the threshold and sets nudgeFired to prevent duplicates.
func (e *Engine) buildNudge(state *loopState) string {
	if state.nudgeFired || state.tokenBudget <= 0 {
		return ""
	}
	threshold := int64(float64(state.tokenBudget) * e.config.CompactAtRatio)
	windowTokens := state.cm.TokensUsed()
	if windowTokens >= threshold {
		state.nudgeFired = true
		return "You are approaching the token budget limit. Please wrap up your work and call the 'done' tool soon. " +
			budgetHint(windowTokens, state.tokenBudget)
	}
	return ""
}
