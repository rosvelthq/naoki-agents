package services

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/application/dto"
	"naokiagents/core/ports"
)

type VerificationRunner struct {
	agent  *AgentRunner
	tools  ports.ToolProvider
	logger ports.Logger
	config PhaseConfig
}

func NewVerificationRunner(agent *AgentRunner, tools ports.ToolProvider, logger ports.Logger, config PhaseConfig) *VerificationRunner {
	return &VerificationRunner{agent: agent, tools: tools, logger: logger, config: config}
}

func (r *VerificationRunner) Run(ctx context.Context, plan dto.SolutionPlan, implSummary string) (dto.VerificationResult, error) {
	r.logger.Info("starting verification phase")

	systemPrompt := "You are a code reviewer verifying that an implementation matches its plan.\n\n" +
		"Review the changes by reading the modified files. If a test strategy is specified, run the tests.\n\n" +
		"When done, provide your verdict as a JSON object with:\n" +
		`- "passed": boolean` + "\n" +
		`- "issues": list of issues found (empty if passed)` + "\n" +
		`- "suggestions": list of improvement suggestions`

	userPrompt := fmt.Sprintf(
		"Plan:\n%s\nImplementation summary:\n%s\n\nTest strategy: %s\n\n"+
			"Please verify the implementation matches the plan and passes tests.",
		formatPlan(plan), implSummary, plan.TestStrategy,
	)

	tools := r.config.FilterTools(r.tools.ListTools())

	result, err := r.agent.Run(ctx, systemPrompt, userPrompt, tools, ports.LLMOptions{})
	if err != nil {
		return dto.VerificationResult{}, fmt.Errorf("verification phase: %w", err)
	}

	vr, err := parseVerificationResult(result.Content)
	if err != nil {
		r.logger.Warn("failed to parse verification result, treating as failed",
			ports.F("error", err.Error()),
		)
		return dto.VerificationResult{
			Passed: false,
			Issues: []string{"failed to parse verification output: " + err.Error()},
		}, nil
	}

	return vr, nil
}

func formatPlan(plan dto.SolutionPlan) string {
	s := ""
	for _, step := range plan.Steps {
		s += fmt.Sprintf("  %d. [%s] %s → %s\n", step.Order, step.Action, step.File, step.Description)
	}
	return s
}

func parseVerificationResult(content string) (dto.VerificationResult, error) {
	var vr dto.VerificationResult
	if err := json.Unmarshal([]byte(content), &vr); err != nil {
		return dto.VerificationResult{}, fmt.Errorf("parse verification result: %w", err)
	}
	return vr, nil
}
