package hatsu

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/services/agentloop"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

func (s *loopState) runLoop(ctx context.Context) agentloop.RunResult {
	for {
		if err := ctx.Err(); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return s.result(agentloop.StopBudgetWallClock)
			}
			return s.result(agentloop.StopCancelled)
		}

		if _, hit := s.budgetGuard(); hit {
			return s.result(agentloop.StopBudgetIterations)
		}

		s.nudgeIfNeeded()
		s.compactIfNeeded()
		s.iterate()

		resp, err := s.callLLM(ctx)
		if err != nil {
			s.emitTurn(ctx, nil, err)
			s.logger.Log(domainlog.NewError("agentloop: llm call failed",
				domainlog.Fields("iteration", s.iterations, "tokens", s.totalTokens, "err", err)))
			s.lastContent = fmt.Sprintf("llm call failed at iteration %d: %v", s.iterations, err)
			if errors.Is(err, output.ErrLLMRefusal) {
				return s.result(agentloop.StopProviderError)
			}
			if errors.Is(err, context.DeadlineExceeded) {
				return s.result(agentloop.StopBudgetWallClock)
			}
			return s.result(agentloop.StopProviderError)
		}
		s.emitTurn(ctx, &resp, nil)
		s.totalTokens += resp.Usage.TotalTokens
		s.totalCost += resp.Usage.CostUSD

		if len(resp.ToolCalls) == 0 {
			s.messages = append(s.messages, output.LLMMessage{
				Role:             output.LLMRoleAssistant,
				Content:          resp.Content,
				ReasoningContent: resp.ReasoningContent,
			})
			s.lastContent = resp.Content
			if resp.FinishReason == output.FinishStop {
				return s.result(agentloop.StopDone)
			}
			continue
		}

		s.messages = append(s.messages, output.LLMMessage{
			Role:             output.LLMRoleAssistant,
			Content:          resp.Content,
			ReasoningContent: resp.ReasoningContent,
			ToolCalls:        resp.ToolCalls,
		})
		if resp.Content != "" {
			s.lastContent = resp.Content
		}

		results := s.executeBatch(ctx, resp.ToolCalls)
		for i, tc := range resp.ToolCalls {
			if tc.Name == updatePlanToolName {
				s.latestUpdatePlanCallID = results[i].callID
			}
		}
		for _, r := range results {
			s.messages = append(s.messages, output.LLMMessage{
				Role:    toolResultRole(r.callID),
				Content: r.content,
			})
			if r.abort {
				if r.content != "" {
					s.lastContent = r.content
				}
				if r.stop != "" {
					return s.result(r.stop)
				}
				return s.result(agentloop.StopToolError)
			}
		}

		if st := s.stall.Record(resp.ToolCalls); st != stallNone {
			if s.stall.ShouldAbort() {
				return s.result(agentloop.StopStalled)
			}
			s.messages = append(s.messages, output.LLMMessage{
				Role:    output.LLMRoleUser,
				Content: s.stall.NudgeMessage(),
			})
		}
	}
}

func (s *loopState) result(reason agentloop.StopReason) agentloop.RunResult {
	return agentloop.RunResult{
		StopReason:     reason,
		IterationCount: s.iterations,
		TokensUsed:     s.totalTokens,
		CostUSD:        s.totalCost,
		FinalMessage:   s.finalContent(),
	}
}

func (s *loopState) callLLM(ctx context.Context) (output.LLMSendResponse, error) {
	// Retry policy is delegated to the LLM adapter.
	// The loop intentionally does a single send per iteration.
	return s.llm.SendMessage(ctx, s.messages, toolSchemas(s.tools), output.LLMSendOptions{
		Model:          s.cfg.Model,
		Temperature:    s.cfg.Temperature,
		ReusablePrefix: s.cfg.ReusablePrefix,
	})
}
