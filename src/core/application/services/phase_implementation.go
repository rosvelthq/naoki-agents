package services

import (
	"context"
	"fmt"

	"naokiagents/core/application/dto"
	"naokiagents/core/ports"
)

type ImplementationRunner struct {
	agent   *AgentRunner
	tools   ports.ToolProvider
	logger  ports.Logger
	config  PhaseConfig
	llmOpts ports.LLMOptions
}

func NewImplementationRunner(agent *AgentRunner, tools ports.ToolProvider, logger ports.Logger, config PhaseConfig, llmOpts ports.LLMOptions) *ImplementationRunner {
	return &ImplementationRunner{agent: agent, tools: tools, logger: logger, config: config, llmOpts: llmOpts}
}

func (r *ImplementationRunner) Run(ctx context.Context, plan dto.SolutionPlan) (string, error) {
	r.logger.Info("starting implementation phase", ports.F("steps", len(plan.Steps)))

	systemPrompt := ImplementationSystemPrompt()

	userPrompt := "Implementation plan:\n"
	for _, step := range plan.Steps {
		userPrompt += fmt.Sprintf("  %d. [%s] %s → %s\n", step.Order, step.Action, step.File, step.Description)
	}
	if plan.TestStrategy != "" {
		userPrompt += "\nTest strategy: " + plan.TestStrategy + "\n"
	}

	tools := r.config.FilterTools(r.tools.ListTools())

	result, err := r.agent.Run(ctx, systemPrompt, userPrompt, tools, r.llmOpts)
	if err != nil {
		return "", fmt.Errorf("implementation phase: %w", err)
	}

	return result.Content, nil
}
