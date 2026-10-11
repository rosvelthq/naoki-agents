package hatsu

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime"
)

func (s *loopState) runLoop(ctx context.Context) (agentruntime.Result, error) {
	for {
		if s.shouldStop(ctx) {
			return s.result(agentruntime.StopInterrupted), nil
		}
		if err := ctx.Err(); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return s.result(agentruntime.StopBudgetWallClock), nil
			}
			return s.result(agentruntime.StopCancelled), nil
		}

		if _, hit := s.budgetGuard(); hit {
			return s.result(agentruntime.StopBudgetIterations), nil
		}

		if err := s.injectInbound(ctx); err != nil {
			return s.result(agentruntime.StopPersistenceError), err
		}

		if err := s.nudgeIfNeeded(ctx); err != nil {
			return s.result(agentruntime.StopPersistenceError), err
		}
		s.compactIfNeeded()
		s.iterate()

		resp, err := s.callLLMWatchingInterrupts(ctx)
		if err != nil {
			s.emitTurn(ctx, nil, err)
			if s.logger != nil {
				s.logger.Error("agentloop: llm call failed", "iteration", s.iterations, "tokens", s.totalTokens, "err", err.Error())
			}
			s.lastContent = fmt.Sprintf("llm call failed at iteration %d: %v", s.iterations, err)
			// An interrupt that cancelled the call surfaces as a provider error;
			// report it as what it was.
			if s.shouldStop(ctx) {
				return s.result(agentruntime.StopInterrupted), nil
			}
			// Prefer the loop's own wall-clock over wrapped provider errors: adapters
			// historically rewrote deadline exceeded as "transient provider error".
			if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
				return s.result(agentruntime.StopBudgetWallClock), nil
			}
			if errors.Is(err, llm.ErrRefusal) {
				return s.result(agentruntime.StopProviderError), nil
			}
			return s.result(agentruntime.StopProviderError), nil
		}
		s.totalTokens += resp.Usage.TotalTokens

		if len(resp.ToolCalls) == 0 {
			msg := llm.Message{
				Role:             llm.RoleAssistant,
				Content:          resp.Content,
				ReasoningContent: resp.ReasoningContent,
			}
			s.messages = append(s.messages, msg)
			if err := s.emitAppend(ctx, msg); err != nil {
				return s.result(agentruntime.StopPersistenceError), err
			}
			s.emitTurn(ctx, &resp, nil)
			s.lastContent = resp.Content
			if resp.FinishReason == llm.FinishStop {
				return s.result(agentruntime.StopDone), nil
			}
			continue
		}

		msg := llm.Message{
			Role:             llm.RoleAssistant,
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

		// Some providers stream only tool-call argument chunks and withhold the
		// parallel assistant text until the end. Flush that text before tools so
		// the UI paints speak → execute (not tools, then a late bubble).
		s.flushUnstreamedContent(ctx, resp.Content)

		results := s.executeBatch(ctx, resp.ToolCalls)
		for i, tc := range resp.ToolCalls {
			if tc.Name == s.cfg.PinnedTool {
				s.latestUpdatePlanCallID = results[i].callID
			}
		}

		if err := s.emitAppend(ctx, msg); err != nil {
			return s.result(agentruntime.StopPersistenceError), err
		}
		s.emitTurn(ctx, &resp, nil)

		for _, r := range results {
			if r.stop == agentruntime.StopAwaitingUser {
				// HITL: keep assistant tool_calls in history; do not persist a
				// tool_result — the user's answer becomes that result later.
				s.emitToolResult(ctx, r.call, r.output, r.err)
				if r.content != "" {
					s.lastContent = r.content
				}
				return s.result(agentruntime.StopAwaitingUser), nil
			}
			toolMsg := llm.Message{
				Role:    toolResultRole(r.callID),
				Content: r.content,
			}
			s.messages = append(s.messages, toolMsg)
			if err := s.emitAppend(ctx, toolMsg); err != nil {
				return s.result(agentruntime.StopPersistenceError), err
			}
			s.emitToolResult(ctx, r.call, r.output, r.err)
			if r.abort {
				if r.content != "" {
					s.lastContent = r.content
				}
				if r.stop != "" {
					return s.result(r.stop), nil
				}
				return s.result(agentruntime.StopToolError), nil
			}
		}

		if st := s.stall.Record(resp.ToolCalls); st != stallNone {
			if s.stall.ShouldAbort() {
				return s.result(agentruntime.StopStalled), nil
			}
			msg := llm.Message{
				Role:    llm.RoleUser,
				Content: s.stall.NudgeMessage(),
			}
			s.messages = append(s.messages, msg)
			if err := s.emitAppend(ctx, msg); err != nil {
				return s.result(agentruntime.StopPersistenceError), err
			}
		}
	}
}

func (s *loopState) result(reason agentruntime.StopReason) agentruntime.Result {
	return agentruntime.Result{
		StopReason:     reason,
		IterationCount: s.iterations,
		TokensUsed:     s.totalTokens,
		FinalMessage:   s.finalContent(),
		Model:          s.cfg.Model,
	}
}

func (s *loopState) callLLM(ctx context.Context) (llm.SendResponse, error) {
	// Retry policy is delegated to the LLM adapter.
	// The loop intentionally does a single send per iteration.
	opts := llm.SendOptions{
		Model:          s.cfg.Model,
		Temperature:    s.cfg.Temperature,
		ReusablePrefix: s.cfg.ReusablePrefix,
	}
	s.streamedContent.Reset()
	if s.events != nil && s.events.OnContentDelta != nil {
		onDelta := s.events.OnContentDelta
		opts.OnContentDelta = func(delta string) {
			s.streamedContent.WriteString(delta)
			onDelta(ctx, delta)
		}
	}
	if s.events != nil && s.events.OnToolCallAnnounced != nil {
		onAnnounced := s.events.OnToolCallAnnounced
		opts.OnToolCallStarted = func(id, name string) {
			onAnnounced(ctx, id, name)
		}
	}
	return s.llm.SendMessage(ctx, s.messages, toolSchemas(s.tools), opts)
}

// flushUnstreamedContent emits assistant text that arrived only in the final
// response (never as deltas) so clients see it before OnToolCall.
func (s *loopState) flushUnstreamedContent(ctx context.Context, content string) {
	content = strings.TrimSpace(content)
	if content == "" || s.events == nil || s.events.OnContentDelta == nil {
		return
	}
	if strings.TrimSpace(s.streamedContent.String()) != "" {
		return
	}
	s.streamedContent.WriteString(content)
	s.events.OnContentDelta(ctx, content)
}
