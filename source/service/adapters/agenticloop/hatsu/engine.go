package hatsu

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/usecases/tickets/execution/process"
	"naokiagents/service/core/application/usecases/tickets/execution/tools"
	"naokiagents/service/core/ports/output"
)

// Engine implements [process.Loop] over an [output.LLMAgent] and the
// EXECUTION tool dispatcher.
type Engine struct {
	agent  output.LLMAgent
	cfg    Config
	logger output.Logger
}

var _ process.Loop = (*Engine)(nil)

// New constructs an Engine. A nil logger discards output.
func New(agent output.LLMAgent, cfg Config, logger output.Logger) *Engine {
	if logger == nil {
		logger = output.Discard
	}
	return &Engine{agent: agent, cfg: cfg.withDefaults(), logger: logger}
}

// toolResultRole encodes a tool-result message in [output.LLMMessage]
// using the same "tool:<callID>" sentinel the LLMAgent adapter
// recognises. Kept here so this package does not import the adapter.
func toolResultRole(callID string) output.LLMMessageRole {
	return output.LLMMessageRole("tool:" + callID)
}

// Run drives the loop end-to-end. Returns a LoopResult describing how
// the loop ended; never returns a non-nil error in v1 — provider
// failures are mapped to StoppedReasonProviderError + counters so the
// process step can persist a terminal Failed attempt without losing
// the run statistics.
func (e *Engine) Run(ctx context.Context, in process.LoopInput) (process.LoopResult, error) {
	if e.cfg.MaxWallClock > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.cfg.MaxWallClock)
		defer cancel()
	}

	// Cumulative summed usage across iterations is often much larger than
	// a single-turn context-window cap (prompt is re-sent each round).
	// Do not infer the session budget from ModelLimits.ContextWindow —
	// that produced premature BUDGET_TOKENS stops. Zero means uncapped.
	tokenBudget := e.cfg.MaxTokens

	state := &loopState{
		messages: []output.LLMMessage{
			{Role: output.LLMRoleSystem, Content: buildSystemPrompt(in)},
		},
		schemas:     tools.Schemas(),
		dispatcher:  in.Dispatcher,
		failures:    make(map[failureKey]int),
		stall:       newStallDetector(e.cfg.StallThreshold, e.cfg.NoProgressThreshold),
		tokenBudget: tokenBudget,
	}
	return e.runLoop(ctx, state), nil
}

// callLLMWithRetry handles transient provider failures with exponential
// back-off. Permanent / refusal errors return immediately.
func (e *Engine) callLLMWithRetry(ctx context.Context, msgs []output.LLMMessage) (output.LLMAgentResponse, error) {
	var lastErr error
	for attempt := 0; attempt <= e.cfg.MaxLLMRetries; attempt++ {
		if attempt > 0 {
			delay := e.cfg.LLMRetryBaseDelay * time.Duration(1<<uint(attempt-1))
			if delay > e.cfg.LLMRetryMaxDelay {
				delay = e.cfg.LLMRetryMaxDelay
			}
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return output.LLMAgentResponse{}, ctx.Err()
			}
		}
		callCtx := ctx
		var cancel context.CancelFunc
		if e.cfg.LLMTimeout > 0 {
			callCtx, cancel = context.WithTimeout(ctx, e.cfg.LLMTimeout)
		}
		resp, err := e.agent.SendMessage(callCtx, msgs, toolSchemas(), output.LLMAgentOptions{
			Model:       e.cfg.Model,
			Temperature: e.cfg.Temperature,
		})
		if cancel != nil {
			cancel()
		}
		if err == nil {
			return resp, nil
		}
		if !errors.Is(err, output.ErrLLMTransient) {
			return output.LLMAgentResponse{}, err
		}
		lastErr = err
	}
	return output.LLMAgentResponse{}, fmt.Errorf("llm failed after %d attempts: %w", e.cfg.MaxLLMRetries+1, lastErr)
}

// toolSchemas materializes the catalog once per call (cheap; the slice
// is small). Stable order is the dispatcher's responsibility.
func toolSchemas() []output.ToolSchema { return tools.Schemas() }

// loopState carries the per-Run mutable state.
type loopState struct {
	messages    []output.LLMMessage
	schemas     []output.ToolSchema
	dispatcher  *tools.Dispatcher
	failures    map[failureKey]int
	stall       *stallDetector
	tokenBudget int

	iterations  int
	totalTokens int
	totalCost   float64
	lastContent string
	nudgeFired  bool
}

// note bumps the iteration counter and runs guard checks; returns a
// non-nil result when a guard fires.
func (s *loopState) iterate() {
	s.iterations++
}

// budgetGuard returns the stop reason if a budget cap is hit.
func (e *Engine) budgetGuard(s *loopState) (string, bool) {
	if e.cfg.MaxIterations > 0 && s.iterations >= e.cfg.MaxIterations {
		return "iterations", true
	}
	if s.tokenBudget > 0 && s.totalTokens >= s.tokenBudget {
		return "tokens", true
	}
	return "", false
}

// nudgeIfNeeded appends a one-time budget warning when usage crosses
// 75% of the budget.
func (e *Engine) nudgeIfNeeded(s *loopState) {
	if s.nudgeFired || s.tokenBudget <= 0 {
		return
	}
	threshold := int(float64(s.tokenBudget) * 0.75)
	if s.totalTokens >= threshold {
		s.nudgeFired = true
		s.messages = append(s.messages, output.LLMMessage{
			Role: output.LLMRoleUser,
			Content: "You are approaching the token budget. Wrap up and call 'done' soon. " +
				budgetHint(s.totalTokens, s.tokenBudget),
		})
	}
}

// finalContent returns the most recent assistant text, used for the
// PR / tracker comment seed.
func (s *loopState) finalContent() string {
	return strings.TrimSpace(s.lastContent)
}
