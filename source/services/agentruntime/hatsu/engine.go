package hatsu

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime"
)

type Engine struct {
	cfg    Config
	logger agentruntime.Logger
}

var _ agentruntime.Loop = (*Engine)(nil)

func New(cfg Config, logger agentruntime.Logger) *Engine {
	return &Engine{cfg: cfg.withDefaults(), logger: logger}
}

func toolResultRole(callID string) llm.Role {
	return llm.Role("tool:" + callID)
}

func (e *Engine) Run(ctx context.Context, in agentruntime.Input) (agentruntime.Result, error) {
	cfg := e.cfg.merge(in.Options)
	if cfg.MaxWallClock > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.MaxWallClock)
		defer cancel()
	}

	state := &loopState{
		messages:    append(agentruntime.Conversation(nil), in.Conversation...),
		tools:       indexTools(in.Tools),
		llm:         in.LLMClient,
		cfg:         cfg,
		failures:    make(map[failureKey]int),
		stall:       newStallDetector(cfg.StallThreshold, cfg.NoProgressThreshold, cfg.ProductiveTools, cfg.ProductivePathArgs),
		tokenBudget: cfg.MaxTokens,
		logger:      e.logger,
		events:      in.Events,
	}
	result, err := state.runLoop(ctx)
	if in.Events != nil && in.Events.OnFinished != nil {
		in.Events.OnFinished(ctx, result)
	}
	return result, err
}

func indexTools(tools []agentruntime.Tool) map[string]agentruntime.Tool {
	m := make(map[string]agentruntime.Tool, len(tools))
	for _, t := range tools {
		m[t.Schema().Name] = t
	}
	return m
}

func toolSchemas(tools map[string]agentruntime.Tool) []llm.ToolSchema {
	schemas := make([]llm.ToolSchema, 0, len(tools))
	for _, t := range tools {
		schemas = append(schemas, t.Schema())
	}
	return schemas
}

type loopState struct {
	messages    []llm.Message
	tools       map[string]agentruntime.Tool
	llm         llm.Client
	cfg         Config
	failures    map[failureKey]int
	stall       *stallDetector
	tokenBudget int
	logger      agentruntime.Logger
	events      *agentruntime.RunEvents

	iterations  int
	totalTokens int
	lastContent string
	nudgeFired  bool

	// streamedContent tracks OnContentDelta bytes for the in-flight LLM call so
	// we can flush final Content that never arrived as deltas before tools run.
	streamedContent strings.Builder

	// latestUpdatePlanCallID pins the most recent update_plan tool result so
	// compaction never elides the agent's active checklist.
	latestUpdatePlanCallID string
}

func (s *loopState) injectInbound(ctx context.Context) error {
	if s.events == nil || s.events.PullInboundMessages == nil {
		return nil
	}
	msgs, err := s.events.PullInboundMessages(ctx)
	if err != nil {
		return err
	}
	for _, msg := range msgs {
		if msg.Role == "" {
			msg.Role = llm.RoleUser
		}
		// Already persisted at enqueue time — inject into the live transcript only.
		s.messages = append(s.messages, msg)
	}
	return nil
}

// shouldStop asks whether a user interrupted the turn from any replica. It is
// best-effort: a failed check is logged and the turn goes on, because losing a
// running turn to a read blip is worse than noticing an interrupt one
// iteration late.
func (s *loopState) shouldStop(ctx context.Context) bool {
	if s.events == nil || s.events.ShouldStop == nil {
		return false
	}
	stop, err := s.events.ShouldStop(context.WithoutCancel(ctx))
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("agentloop: interrupt check failed", "iteration", s.iterations, "err", err.Error())
		}
		return false
	}
	return stop
}

// callLLMWatchingInterrupts makes one LLM call and, while it is in flight,
// polls ShouldStop: an interrupt that reached another replica cancels the call
// within cfg.InterruptPollEvery instead of waiting for the next iteration (a
// response without tools has no next iteration). The cancelled call then ends
// the turn as INTERRUPTED through the provider-error path.
func (s *loopState) callLLMWatchingInterrupts(ctx context.Context) (llm.SendResponse, error) {
	if s.events == nil || s.events.ShouldStop == nil {
		return s.callLLM(ctx)
	}
	every := s.cfg.InterruptPollEvery // read here: the goroutine may outlive the call briefly
	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-finished:
				return
			case <-callCtx.Done():
				return
			case <-ticker.C:
				if s.shouldStop(ctx) {
					cancel()
					return
				}
			}
		}
	}()
	return s.callLLM(callCtx)
}

func (s *loopState) iterate() { s.iterations++ }

func (s *loopState) budgetGuard() (string, bool) {
	if s.cfg.MaxIterations > 0 && s.iterations >= s.cfg.MaxIterations {
		return "iterations", true
	}
	return "", false
}

const (
	tokenBudgetFraction = 0.75 // single token-budget nudge
)

func wrapUpInstruction(detail string) string {
	return "You are approaching the " + detail + ". Stop starting new work. " +
		"Finalize and preserve what you already have, then end the task cleanly now. " +
		"Do not rush new changes."
}

func (s *loopState) nudgeIfNeeded(ctx context.Context) error {
	return s.tokenNudgeIfNeeded(ctx)
}

func (s *loopState) tokenNudgeIfNeeded(ctx context.Context) error {
	if s.nudgeFired || s.tokenBudget <= 0 {
		return nil
	}
	if s.totalTokens >= int(float64(s.tokenBudget)*tokenBudgetFraction) {
		s.nudgeFired = true
		msg := llm.Message{
			Role:    llm.RoleUser,
			Content: wrapUpInstruction("token budget") + " " + budgetHint(s.totalTokens, s.tokenBudget),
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
