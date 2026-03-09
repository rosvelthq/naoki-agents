package services

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/application/dto"
	"naokiagents/core/domain/agent"
	"naokiagents/core/ports"
)

// RunPlanning produces a SolutionPlan from the ProblemSummary and ExplorationNotes.
// Uses a medium-tier model with a single LLM call.
func RunPlanning(
	ctx context.Context,
	summary dto.ProblemSummary,
	notes dto.ExplorationNotes,
	llm ports.LLMClient,
	logger ports.Logger,
	config PhaseConfig,
	models map[agent.ModelTier]string,
) (dto.SolutionPlan, int64, error) {
	logger.Info("starting planning phase")

	prompt := fmt.Sprintf(
		`Create a detailed implementation plan for the following problem.

Problem Summary: %s
Root Cause Hypothesis: %s
Files Involved: %v
Constraints: %v

Exploration Context:
- Relevant files: %v
- Dependencies: %v
- Affected parts: %v

Create a step-by-step plan. Each step must specify:
- order: sequential number
- description: what to do
- file: which file to modify/create
- action: one of "modify", "create", "delete", "run"

Respond with a JSON object:
{
  "steps": [{"order": 1, "description": "...", "file": "...", "action": "modify"}],
  "files_to_modify": ["existing_file.go"],
  "files_to_create": ["new_file.go"],
  "test_strategy": "description of how to verify the changes"
}`,
		summary.Summary, summary.RootCauseHypothesis,
		summary.FilesInvolved, summary.Constraints,
		notes.RelevantFiles, notes.Dependencies, notes.AffectedParts,
	)

	model := models[config.ModelTier]
	messages := []ports.LLMMessage{
		{Role: ports.RoleUser, Content: prompt},
	}

	planCtx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()

	resp, err := llm.SendMessage(planCtx, messages, nil, ports.LLMOptions{Model: model})
	if err != nil {
		return dto.SolutionPlan{}, 0, fmt.Errorf("planning phase: %w", err)
	}

	tokensUsed := int64(resp.Usage.TotalTokens)

	var plan dto.SolutionPlan
	if err := json.Unmarshal([]byte(resp.Content), &plan); err != nil {
		return dto.SolutionPlan{}, tokensUsed,
			fmt.Errorf("planning phase: parse response: %w", err)
	}

	// Validate plan
	if err := validatePlan(plan); err != nil {
		return dto.SolutionPlan{}, tokensUsed,
			fmt.Errorf("planning phase: invalid plan: %w", err)
	}

	return plan, tokensUsed, nil
}

func validatePlan(plan dto.SolutionPlan) error {
	if len(plan.Steps) == 0 {
		return fmt.Errorf("plan has no steps")
	}

	seen := make(map[int]bool)
	for _, step := range plan.Steps {
		if step.File == "" && step.Action != "run" {
			return fmt.Errorf("step %d missing file", step.Order)
		}
		if step.Description == "" {
			return fmt.Errorf("step %d missing description", step.Order)
		}
		if seen[step.Order] {
			return fmt.Errorf("duplicate step order %d", step.Order)
		}
		seen[step.Order] = true
	}

	return nil
}
