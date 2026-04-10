package muttsu1

import (
	"context"
	"fmt"

	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// ImplementationResult contains the outcome of the implementation phase.
type ImplementationResult struct {
	Summary  string
	IsDone   bool // Agent explicitly called "done" tool
	Returned bool // Agent explicitly called "return_to_author" tool
}

type ImplementationRunner struct {
	agentPhaseRunner
}

func NewImplementationRunner(agent *AgentRunner, tools output.ToolProvider, logger output.Logger, config PhaseConfig, llmOpts ports.LLMOptions) *ImplementationRunner {
	return &ImplementationRunner{agentPhaseRunner{agent: agent, tools: tools, logger: logger, config: config, llmOpts: llmOpts}}
}

func (r *ImplementationRunner) Run(ctx context.Context, plan SolutionPlan) (ImplementationResult, error) {
	r.logger.Info("starting implementation phase", ports.F("steps", len(plan.Steps)))

	systemPrompt := ImplementationSystemPrompt()

	userPrompt := "Implementation plan:\n"
	for _, step := range plan.Steps {
		userPrompt += fmt.Sprintf("  %d. [%s] %s → %s\n", step.Order, step.Action, step.File, step.Description)
	}
	if plan.TestStrategy != "" {
		userPrompt += "\nTest strategy: " + plan.TestStrategy + "\n"
	}

	// Combine regular tools with virtual tools for explicit completion signaling.
	tools := r.config.FilterTools(r.tools.ListTools())
	tools = append(tools, VirtualTools()...)

	result, err := r.agent.Run(ctx, systemPrompt, userPrompt, tools, r.llmOpts)
	if err != nil {
		return ImplementationResult{}, fmt.Errorf("implementation phase: %w", err)
	}

	return ImplementationResult{
		Summary:  result.Content,
		IsDone:   result.Status == AgentStatusDone,
		Returned: result.Status == AgentStatusReturned,
	}, nil
}
