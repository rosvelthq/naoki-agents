package muttsu1

import (
	"context"
	"fmt"

	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

type PlanningRunner struct {
	llmPhaseRunner
}

func NewPlanningRunner(llm output.LLMClient, logger output.Logger, config PhaseConfig, llmOpts ports.LLMOptions) *PlanningRunner {
	return &PlanningRunner{llmPhaseRunner{llm: llm, logger: logger, config: config, llmOpts: llmOpts}}
}

func (r *PlanningRunner) Run(ctx context.Context, summary ProblemSummary, notes ExplorationNotes) (SolutionPlan, error) {
	r.logger.Info("starting planning phase")

	systemPrompt := PlanningSystemPrompt()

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
	}, nil, r.llmOpts)
	if err != nil {
		return SolutionPlan{}, fmt.Errorf("planning LLM call: %w", err)
	}

	plan, err := parseSolutionPlan(resp.Content)
	if err != nil {
		return SolutionPlan{}, fmt.Errorf("planning phase: failed to parse plan: %w", err)
	}

	if err := validatePlan(plan); err != nil {
		return SolutionPlan{}, fmt.Errorf("planning phase: invalid plan: %w", err)
	}

	return plan, nil
}

func parseSolutionPlan(content string) (SolutionPlan, error) {
	var plan SolutionPlan
	if err := extractJSON(content, &plan); err != nil {
		return SolutionPlan{}, fmt.Errorf("parse solution plan: %w", err)
	}
	return plan, nil
}

func validatePlan(plan SolutionPlan) error {
	// An empty plan is valid — it means "nothing to do" (e.g., work already complete).
	// The engine handles this by short-circuiting to completion.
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
