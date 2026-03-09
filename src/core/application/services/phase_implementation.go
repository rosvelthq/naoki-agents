package services

import (
	"context"
	"fmt"

	"naokiagents/core/application/dto"
	"naokiagents/core/ports"
)

type ImplementationRunner struct {
	agent  *AgentRunner
	tools  ports.ToolProvider
	logger ports.Logger
	config PhaseConfig
}

func NewImplementationRunner(agent *AgentRunner, tools ports.ToolProvider, logger ports.Logger, config PhaseConfig) *ImplementationRunner {
	return &ImplementationRunner{agent: agent, tools: tools, logger: logger, config: config}
}

func (r *ImplementationRunner) Run(ctx context.Context, plan dto.SolutionPlan) (string, error) {
	r.logger.Info("starting implementation phase", ports.F("steps", len(plan.Steps)))

	systemPrompt := "You are a software engineer implementing changes according to a plan. " +
		"Follow the plan step by step. Use the available tools to read, write, and edit files.\n\n" +
		"After completing all steps, commit the changes with a descriptive message.\n" +
		"If you encounter an impediment that prevents completing a step, explain the issue clearly."

	userPrompt := "Implementation plan:\n"
	for _, step := range plan.Steps {
		userPrompt += fmt.Sprintf("  %d. [%s] %s → %s\n", step.Order, step.Action, step.File, step.Description)
	}
	if plan.TestStrategy != "" {
		userPrompt += "\nTest strategy: " + plan.TestStrategy + "\n"
	}

	tools := r.config.FilterTools(r.tools.ListTools())

	result, err := r.agent.Run(ctx, systemPrompt, userPrompt, tools, ports.LLMOptions{})
	if err != nil {
		return "", fmt.Errorf("implementation phase: %w", err)
	}

	return result.Content, nil
}
