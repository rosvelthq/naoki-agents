package services

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/core/application/dto"
	"naokiagents/core/domain/tool"
)

// RunImplementation executes the solution plan using the agent runner with
// write tools. Returns tokens used — side effects are worktree changes.
func RunImplementation(
	ctx context.Context,
	plan dto.SolutionPlan,
	runner *AgentRunner,
	tools []tool.Tool,
	config PhaseConfig,
) (int64, error) {
	systemPrompt := config.SystemPrompt
	if systemPrompt == "" {
		systemPrompt = `You are a code implementation agent. Follow the provided plan step by step.

RULES:
- Execute each step in order.
- Use the available tools to write files, edit files, run commands, and commit changes.
- If you encounter an impediment on a step, note it and continue with the next step if possible.
- When all steps are complete, respond with a summary of what was done.`
	}

	// Build the user prompt with the plan
	var sb strings.Builder
	sb.WriteString("Execute the following implementation plan:\n\n")
	for _, step := range plan.Steps {
		sb.WriteString(fmt.Sprintf("Step %d [%s] %s: %s\n",
			step.Order, step.Action, step.File, step.Description))
	}

	if plan.TestStrategy != "" {
		sb.WriteString(fmt.Sprintf("\nTest strategy: %s\n", plan.TestStrategy))
	}

	result, err := runner.Run(ctx, systemPrompt, sb.String(), tools, config.ModelTier)
	if err != nil {
		return result.TokensUsed, fmt.Errorf("implementation phase: %w", err)
	}

	return result.TokensUsed, nil
}
