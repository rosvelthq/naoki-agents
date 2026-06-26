package hatsu

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

type Engine struct {
	cfg    Config
	logger output.Logger
}

var _ agentloop.AgentLoop = (*Engine)(nil)

func New(cfg Config, logger output.Logger) *Engine {
	if logger == nil {
		logger = output.Discard
	}
	return &Engine{cfg: cfg.withDefaults(), logger: logger}
}

func toolResultRole(callID string) output.LLMMessageRole {
	return output.LLMMessageRole("tool:" + callID)
}

func (e *Engine) Run(ctx context.Context, in agentloop.RunInput) (agentloop.RunResult, error) {
	cfg := e.cfg.merge(in.Options)
	if cfg.MaxWallClock > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.MaxWallClock)
		defer cancel()
	}

	state := &loopState{
		messages:    append(agentloop.Conversation(nil), in.Conversation...),
		tools:       indexTools(in.Tools),
		llm:         in.LLMClient,
		cfg:         cfg,
		failures:    make(map[failureKey]int),
		stall:       newStallDetector(cfg.StallThreshold, cfg.NoProgressThreshold),
		tokenBudget: cfg.MaxTokens,
		startedAt:   time.Now(),
		logger:      e.logger,
		events:      in.Events,
	}
	result, err := state.runLoop(ctx)
	if in.Events != nil && in.Events.OnFinished != nil {
		in.Events.OnFinished(ctx, result)
	}
	return result, err
}

func indexTools(tools []agentloop.Tool) map[string]agentloop.Tool {
	m := make(map[string]agentloop.Tool, len(tools))
	for _, t := range tools {
		m[t.Schema().Name] = t
	}
	return m
}

func toolSchemas(tools map[string]agentloop.Tool) []output.ToolSchema {
	schemas := make([]output.ToolSchema, 0, len(tools))
	for _, t := range tools {
		schemas = append(schemas, t.Schema())
	}
	return schemas
}

type loopState struct {
	messages    []output.LLMMessage
	tools       map[string]agentloop.Tool
	llm         output.LLMClient
	cfg         Config
	failures    map[failureKey]int
	stall       *stallDetector
	tokenBudget int
	logger      output.Logger
	events      *agentloop.RunEvents

	startedAt time.Time

	iterations          int
	totalTokens         int
	totalCost           float64
	lastContent         string
	nudgeFired          bool
	deadlineNudge1Fired bool
	deadlineNudge2Fired bool

	// latestUpdatePlanCallID pins the most recent update_plan tool result so
	// compaction never elides the agent's active checklist.
	latestUpdatePlanCallID string
}

func (s *loopState) iterate() { s.iterations++ }

func (s *loopState) budgetGuard() (string, bool) {
	if s.cfg.MaxIterations > 0 && s.iterations >= s.cfg.MaxIterations {
		return "iterations", true
	}
	return "", false
}

const (
	tokenBudgetFraction   = 0.75 // single token-budget nudge
	softDeadlineFraction  = 0.60 // first, gentle wall-clock nudge
	finalDeadlineFraction = 0.85 // second, forceful wall-clock nudge
)

func wrapUpInstruction(detail string) string {
	return "You are approaching the " + detail + ". Stop starting new work. " +
		"Finalize and preserve what you already have, then end the task cleanly now. " +
		"Do not rush new changes."
}

func finalWrapUpInstruction() string {
	return "TIME IS ALMOST UP. Stop immediately — do not start or continue any new work. " +
		"Preserve and finalize everything you have already completed and that builds, then " +
		"END THE TASK NOW with a summary of what is complete and what remains. Acting now is " +
		"mandatory; if you keep working you will be cut off and lose unfinished changes."
}

func (s *loopState) nudgeIfNeeded(ctx context.Context) error {
	if err := s.tokenNudgeIfNeeded(ctx); err != nil {
		return err
	}
	return s.deadlineNudgeIfNeeded(ctx)
}

func (s *loopState) tokenNudgeIfNeeded(ctx context.Context) error {
	if s.nudgeFired || s.tokenBudget <= 0 {
		return nil
	}
	if s.totalTokens >= int(float64(s.tokenBudget)*tokenBudgetFraction) {
		s.nudgeFired = true
		msg := output.LLMMessage{
			Role:    output.LLMRoleUser,
			Content: wrapUpInstruction("token budget") + " " + budgetHint(s.totalTokens, s.tokenBudget),
		}
		s.messages = append(s.messages, msg)
		return s.emitAppend(ctx, msg)
	}
	return nil
}

func (s *loopState) deadlineNudgeIfNeeded(ctx context.Context) error {
	if s.cfg.MaxWallClock <= 0 || s.startedAt.IsZero() {
		return nil
	}
	elapsed := time.Since(s.startedAt)
	budget := float64(s.cfg.MaxWallClock)

	if !s.deadlineNudge2Fired && elapsed >= time.Duration(budget*finalDeadlineFraction) {
		s.deadlineNudge2Fired = true
		s.deadlineNudge1Fired = true // subsumes the gentle stage
		msg := output.LLMMessage{
			Role:    output.LLMRoleUser,
			Content: finalWrapUpInstruction(),
		}
		s.messages = append(s.messages, msg)
		return s.emitAppend(ctx, msg)
	}
	if !s.deadlineNudge1Fired && elapsed >= time.Duration(budget*softDeadlineFraction) {
		s.deadlineNudge1Fired = true
		msg := output.LLMMessage{
			Role:    output.LLMRoleUser,
			Content: wrapUpInstruction("time budget"),
		}
		s.messages = append(s.messages, msg)
		return s.emitAppend(ctx, msg)
	}
	return nil
}

func (s *loopState) finalContent() string {
	return strings.TrimSpace(s.lastContent)
}

func budgetHint(used, budget int) string {
	remaining := budget - used
	if remaining < 0 {
		remaining = 0
	}
	return fmt.Sprintf("You have approximately %d tokens remaining out of %d.", remaining, budget)
}
