package hatsu2

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

var _ output.ResolutionEngine = (*Engine)(nil)

// ContextManagerFactory creates a ContextManager for a given token budget and
// LLM options. The composition root (presentation layer) closes over the
// concrete adapter and its configuration.
type ContextManagerFactory func(tokenBudget int64, opts ports.LLMOptions) output.ContextManager

// Engine is the hatsu2 single-loop resolution engine.
type Engine struct {
	llm       output.LLMClient
	workspace output.WorkspaceManager
	jobQueue  output.JobQueue
	logger    output.Logger
	config    Config
	newCM     ContextManagerFactory
}

// New creates a hatsu2 engine with the given dependencies.
func New(
	llm output.LLMClient,
	workspace output.WorkspaceManager,
	jobQueue output.JobQueue,
	logger output.Logger,
	config Config,
	newCM ContextManagerFactory,
) *Engine {
	return &Engine{
		llm:       llm,
		workspace: workspace,
		jobQueue:  jobQueue,
		logger:    logger,
		config:    config,
		newCM:     newCM,
	}
}

// Run implements output.ResolutionEngine.
func (e *Engine) Run(ctx context.Context, j *job.Job, issCtx issue.IssueContext, tools output.ToolProvider) (ports.ExecutionResult, error) {
	log := e.logger.WithJob(j.ID)

	// Derive token budget from model limits.
	limits := e.llm.ModelLimits(e.config.Model)
	tokenBudget := int64(limits.ContextWindow)

	systemPrompt := buildSystemPrompt(issCtx, issCtx.Directives)

	allTools := tools.ListTools()
	allTools = append(allTools, virtualTools()...)

	log.Info("starting hatsu2 loop",
		ports.F("model", e.config.Model),
		ports.F("token_budget", tokenBudget),
		ports.F("tool_count", len(allTools)),
	)

	if e.config.OverallTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.config.OverallTimeout)
		defer cancel()
	}

	// Wire up context manager with model-derived budget.
	cm := e.newCM(tokenBudget, ports.LLMOptions{Model: e.config.Model, Temperature: e.config.Temperature})
	cm.AddMessage(ports.LLMMessage{Role: ports.RoleSystem, Content: systemPrompt})

	state := &loopState{
		cm:          cm,
		allTools:    allTools,
		provider:    tools,
		failures:    make(map[failureKey]int),
		stall:       newStallDetector(e.config.StallThreshold, e.config.NoProgressThreshold),
		tokenBudget: tokenBudget,
	}

	status, totalTokens, err := e.runLoop(ctx, log, state)

	return ports.ExecutionResult{
		Status:     status,
		TokensUsed: totalTokens,
	}, err
}

// isRetryable returns true for errors that are safe to retry.
// It checks the error message for HTTP status codes and signs of transient failures.
func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	retryable := []string{
		"408", "409", "429", "rate limit",
		"500", "502", "503", "server error", "overloaded",
		"timeout", "connection reset", "connection refused",
		"eof", "broken pipe",
	}
	for _, hint := range retryable {
		if strings.Contains(msg, hint) {
			return true
		}
	}
	return false
}

// callLLMWithRetry retries transient errors with exponential backoff.
// The retry limit, base delay and maximum delay are configurable.
func (e *Engine) callLLMWithRetry(ctx context.Context, log output.Logger, state *loopState) (ports.LLMResponse, error) {
	maxRetries := e.config.MaxLLMRetries
	if maxRetries <= 0 {
		maxRetries = 10
	}
	baseDelay := e.config.LLMRetryBaseDelay
	if baseDelay <= 0 {
		baseDelay = 500 * time.Millisecond
	}
	maxDelay := e.config.LLMRetryMaxDelay
	if maxDelay <= 0 {
		maxDelay = 32 * time.Second
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			delay := baseDelay * time.Duration(1<<uint(attempt-1))
			if delay > maxDelay {
				delay = maxDelay
			}
			log.Warn("retrying LLM call",
				ports.F("attempt", attempt+1),
				ports.F("delay", delay.String()),
				ports.F("error", lastErr.Error()),
			)
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return ports.LLMResponse{}, ctx.Err()
			}
		}

		llmCtx := ctx
		var cancel context.CancelFunc
		if e.config.LLMTimeout > 0 {
			llmCtx, cancel = context.WithTimeout(ctx, e.config.LLMTimeout)
		}

		resp, err := e.llm.SendMessage(llmCtx, state.cm.Messages(), state.allTools, ports.LLMOptions{
			Model:       e.config.Model,
			Temperature: e.config.Temperature,
		})
		if cancel != nil {
			cancel()
		}
		if err == nil {
			return resp, nil
		}
		if !isRetryable(err) {
			return ports.LLMResponse{}, err
		}
		lastErr = err
	}
	return ports.LLMResponse{}, fmt.Errorf("LLM failed after %d attempts: %w", maxRetries+1, lastErr)
}
