package hatsu

import (
	"context"
	"fmt"
	"strings"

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
		logger:      e.logger,
		events:      in.Events,
	}
	result := state.runLoop(ctx)
	if in.Events != nil && in.Events.OnFinished != nil {
		in.Events.OnFinished(ctx, result)
	}
	return result, nil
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

	iterations  int
	totalTokens int
	totalCost   float64
	lastContent string
	nudgeFired  bool
}

func (s *loopState) iterate() { s.iterations++ }

func (s *loopState) budgetGuard() (string, bool) {
	if s.cfg.MaxIterations > 0 && s.iterations >= s.cfg.MaxIterations {
		return "iterations", true
	}
	if s.tokenBudget > 0 && s.totalTokens >= s.tokenBudget {
		return "tokens", true
	}
	return "", false
}

func (s *loopState) nudgeIfNeeded() {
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
