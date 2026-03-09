package services

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/application/dto"
	"naokiagents/core/ports"
)

type PlanningRunner struct {
	llm    ports.LLMClient
	logger ports.Logger
	config PhaseConfig
}

func NewPlanningRunner(llm ports.LLMClient, logger ports.Logger, config PhaseConfig) *PlanningRunner {
	return &PlanningRunner{llm: llm, logger: logger, config: config}
}

func (r *PlanningRunner) Run(ctx context.Context, summary dto.ProblemSummary, notes dto.ExplorationNotes) (dto.SolutionPlan, error) {
	r.logger.Info("starting planning phase")

	systemPrompt := "You are a senior software engineer creating a detailed implementation plan. " +
		"Each step must be concrete and specify the exact file and action.\n\n" +
		"Output a JSON object with:\n" +
		`- "steps": array of {"order", "description", "file", "action"} where action is one of: modify, create, delete, run` + "\n" +
		`- "files_to_modify": list of existing files to change` + "\n" +
		`- "files_to_create": list of new files to create` + "\n" +
		`- "test_strategy": description of how to verify the changes`

	userPrompt := fmt.Sprintf(
		"Problem summary: %s\nRoot cause: %s\nFiles involved: %v\nConstraints: %v\n\n"+
			"Exploration observations: %v\nAffected parts: %v",
		summary.Summary, summary.RootCauseHypothesis,
		summary.FilesInvolved, summary.Constraints,
		notes.Observations, notes.AffectedParts,
	)

	resp, err := r.llm.SendMessage(ctx, []ports.LLMMessage{
		{Role: ports.RoleSystem, Content: systemPrompt},
		{Role: ports.RoleUser, Content: userPrompt},
	}, nil, ports.LLMOptions{})
	if err != nil {
		return dto.SolutionPlan{}, fmt.Errorf("planning LLM call: %w", err)
	}

	plan, err := parseSolutionPlan(resp.Content)
	if err != nil {
		return dto.SolutionPlan{}, fmt.Errorf("planning phase: failed to parse plan: %w", err)
	}

	if err := validatePlan(plan); err != nil {
		return dto.SolutionPlan{}, fmt.Errorf("planning phase: invalid plan: %w", err)
	}

	return plan, nil
}

func parseSolutionPlan(content string) (dto.SolutionPlan, error) {
	var plan dto.SolutionPlan
	if err := json.Unmarshal([]byte(content), &plan); err != nil {
		return dto.SolutionPlan{}, fmt.Errorf("parse solution plan: %w", err)
	}
	return plan, nil
}

func validatePlan(plan dto.SolutionPlan) error {
	if len(plan.Steps) == 0 {
		return fmt.Errorf("plan has no steps")
	}
	for i, step := range plan.Steps {
		if step.Description == "" {
			return fmt.Errorf("step %d has no description", i)
		}
		if step.File == "" && step.Action != "run" {
			return fmt.Errorf("step %d has no file specified", i)
		}
	}
	return nil
}
