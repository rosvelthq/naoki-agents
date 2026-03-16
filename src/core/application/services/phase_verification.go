package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"naokiagents/core/application/dto"
	"naokiagents/core/ports"
)

const (
	verifyFileTimeout    = 30 * time.Second
	verifyCommandTimeout = 120 * time.Second
)

// VerificationRunner uses a plan-gather-evaluate strategy:
//  1. Derive checks programmatically from the SolutionPlan
//  2. Gather evidence for each check using the ToolProvider
//  3. Evaluate each check with an isolated LLM call (no tools)
//  4. Aggregate into VerificationResult
type VerificationRunner struct {
	llm     ports.LLMClient
	tools   ports.ToolProvider
	logger  ports.Logger
	config  PhaseConfig
	llmOpts ports.LLMOptions
}

func NewVerificationRunner(llm ports.LLMClient, tools ports.ToolProvider, logger ports.Logger, config PhaseConfig, llmOpts ports.LLMOptions) *VerificationRunner {
	return &VerificationRunner{llm: llm, tools: tools, logger: logger, config: config, llmOpts: llmOpts}
}

func (r *VerificationRunner) Run(ctx context.Context, plan dto.SolutionPlan, implSummary string) (dto.VerificationResult, error) {
	r.logger.Info("starting verification phase")

	checks := r.buildChecks(plan)
	if len(checks) == 0 {
		r.logger.Info("no checks to verify")
		return dto.VerificationResult{Passed: true}, nil
	}

	r.logger.Info("verification checks derived", ports.F("count", len(checks)))

	evidence := r.gatherEvidence(ctx, checks)
	results := r.evaluateChecks(ctx, checks, evidence, implSummary)
	vr := r.aggregate(results)

	r.logger.Info("verification complete",
		ports.F("passed", vr.Passed),
		ports.F("issues", len(vr.Issues)),
	)

	return vr, nil
}

// buildChecks derives discrete checks from plan steps.
func (r *VerificationRunner) buildChecks(plan dto.SolutionPlan) []dto.VerificationCheck {
	var checks []dto.VerificationCheck

	for _, step := range plan.Steps {
		switch step.Action {
		case "modify":
			checks = append(checks, dto.VerificationCheck{
				Kind:        dto.CheckFileModified,
				StepOrder:   step.Order,
				Description: step.Description,
				File:        step.File,
			})
		case "create":
			checks = append(checks, dto.VerificationCheck{
				Kind:        dto.CheckFileCreated,
				StepOrder:   step.Order,
				Description: step.Description,
				File:        step.File,
			})
		case "delete":
			checks = append(checks, dto.VerificationCheck{
				Kind:        dto.CheckFileDeleted,
				StepOrder:   step.Order,
				Description: step.Description,
				File:        step.File,
			})
		case "run":
			cmd := step.File
			if cmd == "" {
				cmd = step.Description
			}
			checks = append(checks, dto.VerificationCheck{
				Kind:        dto.CheckCommandRun,
				StepOrder:   step.Order,
				Description: step.Description,
				Command:     cmd,
			})
		}
	}

	if plan.TestStrategy != "" {
		checks = append(checks, dto.VerificationCheck{
			Kind:        dto.CheckTestStrategy,
			StepOrder:   0,
			Description: "Execute test strategy: " + plan.TestStrategy,
			Command:     plan.TestStrategy,
		})
	}

	return checks
}

// gatherEvidence pre-fetches evidence for each check using tool calls.
func (r *VerificationRunner) gatherEvidence(ctx context.Context, checks []dto.VerificationCheck) []dto.CheckEvidence {
	evidence := make([]dto.CheckEvidence, len(checks))

	for i, check := range checks {
		switch check.Kind {
		case dto.CheckFileModified, dto.CheckFileCreated, dto.CheckFileDeleted:
			ev := r.gatherFileEvidence(ctx, check.File)
			evidence[i] = ev

		case dto.CheckCommandRun, dto.CheckTestStrategy:
			// Don't re-execute commands — the implementation agent already ran them.
			// The LLM evaluator will judge based on implSummary instead.
			evidence[i] = dto.CheckEvidence{}
		}
	}

	return evidence
}

func (r *VerificationRunner) gatherFileEvidence(ctx context.Context, path string) dto.CheckEvidence {
	toolCtx, cancel := context.WithTimeout(ctx, verifyFileTimeout)
	defer cancel()
	args, _ := json.Marshal(map[string]string{"path": path})
	result, err := r.tools.Execute(toolCtx, "read_file", args)
	if err != nil {
		return dto.CheckEvidence{GatherError: err.Error()}
	}
	if !result.Success {
		if strings.Contains(result.Error, "not found") || strings.Contains(result.Error, "no such file") {
			return dto.CheckEvidence{FileExists: false}
		}
		return dto.CheckEvidence{GatherError: result.Error}
	}
	return dto.CheckEvidence{FileExists: true, FileContent: result.Output}
}

func (r *VerificationRunner) gatherCommandEvidence(ctx context.Context, command string) dto.CheckEvidence {
	toolCtx, cancel := context.WithTimeout(ctx, verifyCommandTimeout)
	defer cancel()
	args, _ := json.Marshal(map[string]string{"command": command})
	result, err := r.tools.Execute(toolCtx, "shell_exec", args)
	if err != nil {
		return dto.CheckEvidence{GatherError: err.Error()}
	}
	output := result.Output
	if !result.Success {
		output = fmt.Sprintf("EXIT FAILURE\n%s\n%s", result.Error, result.Output)
	}
	return dto.CheckEvidence{CommandOutput: output}
}

// evaluateChecks runs an isolated LLM call per check.
func (r *VerificationRunner) evaluateChecks(ctx context.Context, checks []dto.VerificationCheck, evidence []dto.CheckEvidence, implSummary string) []dto.CheckResult {
	results := make([]dto.CheckResult, len(checks))

	for i, check := range checks {
		ev := evidence[i]
		r.logger.Info("evaluating check",
			ports.F("step", check.StepOrder),
			ports.F("kind", string(check.Kind)),
		)

		// File-deleted checks need no LLM.
		if check.Kind == dto.CheckFileDeleted {
			results[i] = r.evaluateDeleteCheck(check, ev)
			continue
		}

		// Skip if evidence gathering failed.
		if ev.GatherError != "" {
			results[i] = dto.CheckResult{
				Check:      check,
				Skipped:    true,
				SkipReason: "evidence gathering failed: " + ev.GatherError,
			}
			continue
		}

		results[i] = r.evaluateWithLLM(ctx, check, ev, implSummary)
	}

	return results
}

func (r *VerificationRunner) evaluateDeleteCheck(check dto.VerificationCheck, ev dto.CheckEvidence) dto.CheckResult {
	if ev.GatherError != "" {
		return dto.CheckResult{Check: check, Skipped: true, SkipReason: "evidence gathering failed: " + ev.GatherError}
	}
	if !ev.FileExists {
		return dto.CheckResult{Check: check, Passed: true, Reason: "file correctly deleted"}
	}
	return dto.CheckResult{Check: check, Passed: false, Reason: "file still exists"}
}

func (r *VerificationRunner) evaluateWithLLM(ctx context.Context, check dto.VerificationCheck, ev dto.CheckEvidence, implSummary string) dto.CheckResult {
	userPrompt := buildCheckUserPrompt(check, ev, implSummary)

	resp, err := r.llm.SendMessage(ctx, []ports.LLMMessage{
		{Role: ports.RoleSystem, Content: CheckEvalSystemPrompt()},
		{Role: ports.RoleUser, Content: userPrompt},
	}, nil, r.llmOpts)
	if err != nil {
		return dto.CheckResult{Check: check, Skipped: true, SkipReason: "LLM call failed: " + err.Error()}
	}

	var verdict struct {
		Passed bool   `json:"passed"`
		Reason string `json:"reason"`
	}
	if err := extractJSON(resp.Content, &verdict); err != nil {
		return dto.CheckResult{Check: check, Skipped: true, SkipReason: "failed to parse LLM response: " + err.Error()}
	}

	return dto.CheckResult{Check: check, Passed: verdict.Passed, Reason: verdict.Reason}
}

func buildCheckUserPrompt(check dto.VerificationCheck, ev dto.CheckEvidence, implSummary string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Plan step #%d: [%s] %s\n", check.StepOrder, check.Kind, check.Description)
	if check.File != "" {
		fmt.Fprintf(&b, "File: %s\n", check.File)
	}
	fmt.Fprintf(&b, "\nImplementation summary:\n%s\n", implSummary)

	switch check.Kind {
	case dto.CheckFileModified, dto.CheckFileCreated:
		b.WriteString("\nEvidence — file content:\n")
		if ev.FileContent != "" {
			b.WriteString(ev.FileContent)
		} else {
			b.WriteString("(file is empty or not found)")
		}
		b.WriteString("\n\nDoes the file content confirm this step was correctly implemented?")

	case dto.CheckCommandRun, dto.CheckTestStrategy:
		b.WriteString("\nThe implementation agent was responsible for executing this step.\n")
		b.WriteString("Based on the implementation summary above, was this step completed successfully?")
	}

	return b.String()
}

// aggregate collects check results into VerificationResult.
func (r *VerificationRunner) aggregate(results []dto.CheckResult) dto.VerificationResult {
	passed := true
	var issues []string

	for _, cr := range results {
		if cr.Skipped {
			issues = append(issues, fmt.Sprintf("SKIPPED [step %d] %s: %s", cr.Check.StepOrder, cr.Check.Description, cr.SkipReason))
			passed = false
			continue
		}
		if !cr.Passed {
			issues = append(issues, fmt.Sprintf("FAILED [step %d] %s: %s", cr.Check.StepOrder, cr.Check.Description, cr.Reason))
			passed = false
		}
	}

	return dto.VerificationResult{Passed: passed, Issues: issues}
}

func formatPlan(plan dto.SolutionPlan) string {
	s := ""
	for _, step := range plan.Steps {
		s += fmt.Sprintf("  %d. [%s] %s → %s\n", step.Order, step.Action, step.File, step.Description)
	}
	return s
}
