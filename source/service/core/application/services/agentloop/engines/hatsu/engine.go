package hatsu

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"naokiagents/service/core/application/services/agentloop"
	domainlog "naokiagents/service/core/domain/log"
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
	// Map iteration must not change the reusable request prefix between calls.
	sort.Slice(schemas, func(i, j int) bool { return schemas[i].Name < schemas[j].Name })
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

	// A provider's prompt usage is more accurate than a byte estimate. The byte
	// count lets us account for the messages appended after that response.
	lastContextTokens     int
	lastConversationBytes int
	hasContextUsage       bool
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
			msg.Role = output.LLMRoleUser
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
	checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.cfg.InterruptPollEvery)
	defer cancel()
	stop, err := s.events.ShouldStop(checkCtx)
	if err != nil {
		s.logger.Log(domainlog.NewWarn("agentloop: interrupt check failed",
			domainlog.Fields("iteration", s.iterations, "err", err.Error())))
		return false
	}
	return stop
}

// callLLMWatchingInterrupts makes one LLM call and, while it is in flight,
// polls ShouldStop: an interrupt that reached another replica cancels the call
// within cfg.InterruptPollEvery instead of waiting for the next iteration (a
// response without tools has no next iteration). The cancelled call then ends
// the turn as INTERRUPTED through the provider-error path.
func (s *loopState) callLLMWatchingInterrupts(ctx context.Context) (output.LLMSendResponse, error) {
	ctx, cancelCall := context.WithTimeout(ctx, s.cfg.ModelCallTimeout)
	defer cancelCall()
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
		msg := output.LLMMessage{
			Role:    output.LLMRoleUser,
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
