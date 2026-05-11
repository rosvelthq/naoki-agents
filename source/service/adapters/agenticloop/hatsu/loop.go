package hatsu

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/usecases/tickets/execution/process"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// runLoop is the agentic loop body. It exits via:
//   - the agent calls `done` / `give_up` (virtual-tool stop),
//   - any budget cap (iterations, tokens, wall-clock),
//   - the stall detector aborting,
//   - a non-retriable LLM error (transient errors are retried inside
//     callLLMWithRetry; permanent / refusal short-circuit the loop),
//   - a tool dispatcher failing more than MaxToolFailures times for
//     the same (name, args) tuple.
func (e *Engine) runLoop(ctx context.Context, s *loopState) process.LoopResult {
	for {
		// Wall-clock or context cancellation.
		if err := ctx.Err(); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return s.result(ticketexecution.StoppedReasonBudgetWallClock)
			}
			return s.result(ticketexecution.StoppedReasonCancelled)
		}

		// Budget guards run before the call so we never go over.
		if reason, hit := e.budgetGuard(s); hit {
			switch reason {
			case "iterations":
				return s.result(ticketexecution.StoppedReasonBudgetIterations)
			case "tokens":
				return s.result(ticketexecution.StoppedReasonBudgetTokens)
			}
		}

		e.nudgeIfNeeded(s)

		s.iterate()
		resp, err := e.callLLMWithRetry(ctx, s.messages)
		if err != nil {
			e.logger.Log(domainlog.NewError("hatsu: llm call failed",
				domainlog.Fields("iteration", s.iterations, "tokens", s.totalTokens, "err", err)))
			s.lastContent = fmt.Sprintf("llm call failed at iteration %d: %v", s.iterations, err)
			if errors.Is(err, output.ErrLLMRefusal) {
				return s.result(ticketexecution.StoppedReasonProviderError)
			}
			if errors.Is(err, context.DeadlineExceeded) {
				return s.result(ticketexecution.StoppedReasonBudgetWallClock)
			}
			return s.result(ticketexecution.StoppedReasonProviderError)
		}
		s.totalTokens += resp.Usage.TotalTokens
		s.totalCost += resp.Usage.CostUSD

		// Natural completion: no tool calls and FinishStop. Any
		// FinishLength continues — the model may have more to say.
		if len(resp.ToolCalls) == 0 {
			s.messages = append(s.messages, output.LLMMessage{
				Role:             output.LLMRoleAssistant,
				Content:          resp.Content,
				ReasoningContent: resp.ReasoningContent,
			})
			s.lastContent = resp.Content
			if resp.FinishReason == output.FinishStop {
				// Treat implicit completion as Done — the agent ended
				// without calling the explicit virtual tool.
				return s.result(ticketexecution.StoppedReasonDone)
			}
			continue
		}

		// Append the assistant turn carrying the tool_calls — required
		// for the next round trip to be valid OpenAI-compat shape.
		s.messages = append(s.messages, output.LLMMessage{
			Role:             output.LLMRoleAssistant,
			Content:          resp.Content,
			ReasoningContent: resp.ReasoningContent,
			ToolCalls:        resp.ToolCalls,
		})
		if resp.Content != "" {
			s.lastContent = resp.Content
		}

		// Virtual tools: short-circuit before dispatch (the dispatcher
		// would also handle them, but the loop wants the stop reason
		// without spending an iteration).
		if stop, summary, hit := virtualStop(resp.ToolCalls); hit {
			// Append a tool-result message for each virtual call so
			// the conversation stays well-formed if the loop ever
			// resumes (forward-compat).
			for _, tc := range resp.ToolCalls {
				s.messages = append(s.messages, output.LLMMessage{
					Role:    toolResultRole(tc.ID),
					Content: "ack",
				})
			}
			if summary != "" {
				s.lastContent = summary
			}
			return s.result(stop)
		}

		// Dispatch the regular tools. The dispatcher echoes virtual
		// tools as Abort=true Results too — mirror those into the stop
		// path so a mixed batch (regular + done) still terminates.
		results := e.executeBatch(ctx, resp.ToolCalls, s.dispatcher, s.failures)
		for _, r := range results {
			s.messages = append(s.messages, output.LLMMessage{
				Role:    toolResultRole(r.callID),
				Content: r.content,
			})
			if r.abort {
				return s.result(ticketexecution.StoppedReasonToolError)
			}
		}

		// Stall detector — fires after the round trip so it sees the
		// model's latest move.
		if st := s.stall.Record(resp.ToolCalls); st != stallNone {
			if s.stall.ShouldAbort() {
				return s.result(ticketexecution.StoppedReasonStalled)
			}
			s.messages = append(s.messages, output.LLMMessage{
				Role:    output.LLMRoleUser,
				Content: s.stall.NudgeMessage(),
			})
		}
	}
}

// virtualStop returns the stop reason if any of the calls is a virtual
// tool (done / give_up). The summary is the matching argument value.
func virtualStop(calls []output.LLMToolCall) (ticketexecution.StoppedReason, string, bool) {
	for _, c := range calls {
		switch c.Name {
		case "done":
			return ticketexecution.StoppedReasonDone, decodeStringField(c.Arguments, "summary"), true
		case "give_up":
			return ticketexecution.StoppedReasonGaveUp, decodeStringField(c.Arguments, "reason"), true
		}
	}
	return "", "", false
}

// result snapshots the loopState into a LoopResult.
func (s *loopState) result(reason ticketexecution.StoppedReason) process.LoopResult {
	return process.LoopResult{
		StoppedReason:  reason,
		IterationCount: s.iterations,
		TokensUsed:     s.totalTokens,
		CostUSD:        s.totalCost,
		FinalMessage:   s.finalContent(),
	}
}
