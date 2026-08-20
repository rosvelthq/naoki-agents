package hatsu

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/services/agentloop"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

func (s *loopState) runLoop(ctx context.Context) (agentloop.RunResult, error) {
	for {
		if err := ctx.Err(); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return s.result(agentloop.StopBudgetWallClock), nil
			}
			return s.result(agentloop.StopCancelled), nil
		}

		if _, hit := s.budgetGuard(); hit {
			return s.result(agentloop.StopBudgetIterations), nil
		}

		if err := s.nudgeIfNeeded(ctx); err != nil {
			return s.result(agentloop.StopPersistenceError), err
		}
		s.compactIfNeeded()
		s.iterate()

		resp, err := s.callLLM(ctx)
		if err != nil {
			s.emitTurn(ctx, nil, err)
			s.logger.Log(domainlog.NewError("agentloop: llm call failed",
				domainlog.Fields("iteration", s.iterations, "tokens", s.totalTokens, "err", err.Error())))
			s.lastContent = fmt.Sprintf("llm call failed at iteration %d: %v", s.iterations, err)
			// Prefer the loop's own wall-clock over wrapped provider errors: adapters
			// historically rewrote deadline exceeded as "transient provider error".
			if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
				return s.result(agentloop.StopBudgetWallClock), nil
			}
			if errors.Is(err, output.ErrLLMRefusal) {
				return s.result(agentloop.StopProviderError), nil
			}
			return s.result(agentloop.StopProviderError), nil
		}
		s.totalTokens += resp.Usage.TotalTokens

		if len(resp.ToolCalls) == 0 {
			msg := output.LLMMessage{
				Role:             output.LLMRoleAssistant,
				Content:          resp.Content,
				ReasoningContent: resp.ReasoningContent,
			}
			s.messages = append(s.messages, msg)
			if err := s.emitAppend(ctx, msg); err != nil {
				return s.result(agentloop.StopPersistenceError), err
			}
			s.emitTurn(ctx, &resp, nil)
			s.lastContent = resp.Content
			if resp.FinishReason == output.FinishStop {
				return s.result(agentloop.StopDone), nil
			}
			continue
		}

		msg := output.LLMMessage{
			Role:             output.LLMRoleAssistant,
			Content:          resp.Content,
			ReasoningContent: resp.ReasoningContent,
			ToolCalls:        resp.ToolCalls,
		}
		// Assistant is held in memory first; tools run next. Persistence is
		// assistant then each tool result. StopAwaitingUser skips writing a
		// tool_result so the user answer can fill that slot later (HITL).
		s.messages = append(s.messages, msg)
		if resp.Content != "" {
			s.lastContent = resp.Content
		}

		results := s.executeBatch(ctx, resp.ToolCalls)
		for i, tc := range resp.ToolCalls {
			if tc.Name == updatePlanToolName {
				s.latestUpdatePlanCallID = results[i].callID
			}
		}

		if err := s.emitAppend(ctx, msg); err != nil {
			return s.result(agentloop.StopPersistenceError), err
		}
		s.emitTurn(ctx, &resp, nil)

		for _, r := range results {
			if r.stop == agentloop.StopAwaitingUser {
				// HITL: keep assistant tool_calls in history; do not persist a
				// tool_result — the user's answer becomes that result later.
				s.emitToolResult(ctx, r.call, r.output, r.err)
				if r.content != "" {
					s.lastContent = r.content
				}
				return s.result(agentloop.StopAwaitingUser), nil
			}
			toolMsg := output.LLMMessage{
				Role:    toolResultRole(r.callID),
				Content: r.content,
			}
			s.messages = append(s.messages, toolMsg)
			if err := s.emitAppend(ctx, toolMsg); err != nil {
				return s.result(agentloop.StopPersistenceError), err
			}
			s.emitToolResult(ctx, r.call, r.output, r.err)
			if r.abort {
				if r.content != "" {
					s.lastContent = r.content
				}
				if r.stop != "" {
					return s.result(r.stop), nil
				}
				return s.result(agentloop.StopToolError), nil
			}
		}

		if st := s.stall.Record(resp.ToolCalls); st != stallNone {
			if s.stall.ShouldAbort() {
				return s.result(agentloop.StopStalled), nil
			}
			msg := output.LLMMessage{
				Role:    output.LLMRoleUser,
				Content: s.stall.NudgeMessage(),
			}
			s.messages = append(s.messages, msg)
			if err := s.emitAppend(ctx, msg); err != nil {
				return s.result(agentloop.StopPersistenceError), err
			}
		}
	}
}

func (s *loopState) result(reason agentloop.StopReason) agentloop.RunResult {
	return agentloop.RunResult{
		StopReason:     reason,
		IterationCount: s.iterations,
		TokensUsed:     s.totalTokens,
		FinalMessage:   s.finalContent(),
		Model:          s.cfg.Model,
	}
}

func (s *loopState) callLLM(ctx context.Context) (output.LLMSendResponse, error) {
	// Retry policy is delegated to the LLM adapter.
	// The loop intentionally does a single send per iteration.
	opts := output.LLMSendOptions{
		Model:          s.cfg.Model,
		Temperature:    s.cfg.Temperature,
		ReusablePrefix: s.cfg.ReusablePrefix,
	}
	if s.events != nil && s.events.OnContentDelta != nil {
		onDelta := s.events.OnContentDelta
		opts.OnContentDelta = func(delta string) {
			onDelta(ctx, delta)
		}
	}
	return s.llm.SendMessage(ctx, s.messages, toolSchemas(s.tools), opts)
}
