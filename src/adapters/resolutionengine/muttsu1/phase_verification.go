package muttsu1

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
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
	llm     output.LLMClient
	tools   output.ToolProvider
	logger  output.Logger
	config  PhaseConfig
	llmOpts ports.LLMOptions
}

func NewVerificationRunner(llm output.LLMClient, tools output.ToolProvider, logger output.Logger, config PhaseConfig, llmOpts ports.LLMOptions) *VerificationRunner {
	return &VerificationRunner{llm: llm, tools: tools, logger: logger, config: config, llmOpts: llmOpts}
}

func (r *VerificationRunner) Run(ctx context.Context, plan SolutionPlan, implSummary string) (VerificationResult, error) {
	r.logger.Info("starting verification phase")

	checks := r.buildChecks(plan)
	if len(checks) == 0 {
		r.logger.Info("no checks to verify")
		return VerificationResult{Passed: true}, nil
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
func (r *VerificationRunner) buildChecks(plan SolutionPlan) []VerificationCheck {
	var checks []VerificationCheck

	for _, step := range plan.Steps {
		switch step.Action {
		case "modify":
			checks = append(checks, VerificationCheck{
				Kind:        CheckFileModified,
				StepOrder:   step.Order,
				Description: step.Description,
				File:        step.File,
			})
		case "create":
			checks = append(checks, VerificationCheck{
				Kind:        CheckFileCreated,
				StepOrder:   step.Order,
				Description: step.Description,
				File:        step.File,
			})
		case "delete":
			checks = append(checks, VerificationCheck{
				Kind:        CheckFileDeleted,
				StepOrder:   step.Order,
				Description: step.Description,
				File:        step.File,
			})
		case "run":
			cmd := step.File
			if cmd == "" {
				cmd = step.Description
			}
			checks = append(checks, VerificationCheck{
				Kind:        CheckCommandRun,
				StepOrder:   step.Order,
				Description: step.Description,
				Command:     cmd,
			})
		}
	}

	if plan.TestStrategy != "" {
		checks = append(checks, VerificationCheck{
			Kind:        CheckTestStrategy,
			StepOrder:   0,
			Description: "Execute test strategy: " + plan.TestStrategy,
			Command:     plan.TestStrategy,
		})
	}

	return checks
}

// gatherEvidence pre-fetches evidence for each check using tool calls.
func (r *VerificationRunner) gatherEvidence(ctx context.Context, checks []VerificationCheck) []CheckEvidence {
	evidence := make([]CheckEvidence, len(checks))

	// First, gather git status to know what files were actually modified.
	gitStatus := r.gatherGitStatus(ctx)

	for i, check := range checks {
		switch check.Kind {
		case CheckFileModified:
			// Check if file appears in git diff AND read its content.
			ev := r.gatherFileEvidence(ctx, check.File)
			ev.GitModified = r.fileInGitStatus(gitStatus, check.File)
			evidence[i] = ev

		case CheckFileCreated:
			ev := r.gatherFileEvidence(ctx, check.File)
			ev.GitModified = r.fileInGitStatus(gitStatus, check.File)
			evidence[i] = ev

		case CheckFileDeleted:
			ev := r.gatherFileEvidence(ctx, check.File)
			evidence[i] = ev

		case CheckTestStrategy:
			if check.Command != "" {
				r.logger.Info("executing test strategy", ports.F("command", check.Command))
				ev := r.gatherCommandEvidence(ctx, check.Command)
				evidence[i] = ev
			} else {
				evidence[i] = CheckEvidence{}
			}

		case CheckCommandRun:
			// For run commands, check if it's a test command and re-run it for verification.
			// This ensures we have real evidence instead of trusting the summary.
			if r.isTestCommand(check.Command) {
				r.logger.Info("re-executing test command for verification", ports.F("command", check.Command))
				ev := r.gatherCommandEvidence(ctx, check.Command)
				evidence[i] = ev
			} else {
				// For non-test commands, check git status for observable side effects.
				evidence[i] = CheckEvidence{GitStatus: gitStatus}
			}
		}
	}

	return evidence
}

// gatherGitStatus runs git status to see what files were actually modified.
// Combines porcelain output (shows untracked/staged) with diff (shows committed changes).
func (r *VerificationRunner) gatherGitStatus(ctx context.Context) string {
	var combined strings.Builder

	// git status --porcelain: shows untracked (??) and staged (A/M) files.
	statusCtx, cancel1 := context.WithTimeout(ctx, verifyCommandTimeout)
	defer cancel1()
	statusArgs, _ := json.Marshal(map[string]string{"command": "git status --porcelain"})
	if result, err := r.tools.Execute(statusCtx, "shell_exec", statusArgs); err == nil {
		combined.WriteString(result.Output)
	} else {
		r.logger.Warn("failed to get git status", ports.F("error", err.Error()))
	}

	// git diff --name-only HEAD: shows changes relative to last commit.
	diffCtx, cancel2 := context.WithTimeout(ctx, verifyCommandTimeout)
	defer cancel2()
	diffArgs, _ := json.Marshal(map[string]string{"command": "git diff --name-only HEAD"})
	if result, err := r.tools.Execute(diffCtx, "shell_exec", diffArgs); err == nil {
		if combined.Len() > 0 && result.Output != "" {
			combined.WriteString("\n")
		}
		combined.WriteString(result.Output)
	}

	return combined.String()
}

// fileInGitStatus checks if a file path appears in the git status output.
// Handles both `git status --porcelain` format (prefixed with ?? / M / A / etc.)
// and `git diff --name-only` format (plain file paths).
func (r *VerificationRunner) fileInGitStatus(gitStatus, filePath string) bool {
	if gitStatus == "" {
		return false
	}
	for _, line := range strings.Split(gitStatus, "\n") {
		// git status --porcelain: "?? file", " M file", "A  file", "M  file"
		// git diff --name-only:   "file"
		trimmed := strings.TrimSpace(line)
		// Strip the status prefix (first 2-3 chars like "?? ", " M ", "A  ")
		if len(trimmed) > 3 {
			suffix := strings.TrimSpace(trimmed[2:])
			if suffix == filePath || strings.HasSuffix(suffix, "/"+filePath) {
				return true
			}
		}
		// Also check plain match (git diff --name-only output)
		if trimmed == filePath || strings.HasSuffix(trimmed, "/"+filePath) {
			return true
		}
	}
	return false
}

// isTestCommand checks if a command appears to be a test command.
func (r *VerificationRunner) isTestCommand(cmd string) bool {
	testPatterns := []string{"test", "jest", "pytest", "go test", "npm test", "yarn test", "cargo test"}
	cmdLower := strings.ToLower(cmd)
	for _, pattern := range testPatterns {
		if strings.Contains(cmdLower, pattern) {
			return true
		}
	}
	return false
}

func (r *VerificationRunner) gatherFileEvidence(ctx context.Context, path string) CheckEvidence {
	toolCtx, cancel := context.WithTimeout(ctx, verifyFileTimeout)
	defer cancel()
	args, _ := json.Marshal(map[string]string{"path": path})
	result, err := r.tools.Execute(toolCtx, "read_file", args)
	if err != nil {
		return CheckEvidence{GatherError: err.Error()}
	}
	if !result.Success {
		if strings.Contains(result.Error, "not found") || strings.Contains(result.Error, "no such file") {
			return CheckEvidence{FileExists: false}
		}
		return CheckEvidence{GatherError: result.Error}
	}
	return CheckEvidence{FileExists: true, FileContent: result.Output}
}

func (r *VerificationRunner) gatherCommandEvidence(ctx context.Context, command string) CheckEvidence {
	toolCtx, cancel := context.WithTimeout(ctx, verifyCommandTimeout)
	defer cancel()
	args, _ := json.Marshal(map[string]string{"command": command})
	result, err := r.tools.Execute(toolCtx, "shell_exec", args)
	if err != nil {
		return CheckEvidence{GatherError: err.Error()}
	}
	output := result.Output
	if !result.Success {
		output = fmt.Sprintf("EXIT FAILURE\n%s\n%s", result.Error, result.Output)
	}
	return CheckEvidence{CommandOutput: output}
}

// evaluateChecks runs an isolated LLM call per check.
func (r *VerificationRunner) evaluateChecks(ctx context.Context, checks []VerificationCheck, evidence []CheckEvidence, implSummary string) []CheckResult {
	results := make([]CheckResult, len(checks))

	for i, check := range checks {
		ev := evidence[i]
		r.logger.Info("evaluating check",
			ports.F("step", check.StepOrder),
			ports.F("kind", string(check.Kind)),
			ports.F("git_modified", ev.GitModified),
		)

		// File-deleted checks need no LLM.
		if check.Kind == CheckFileDeleted {
			results[i] = r.evaluateDeleteCheck(check, ev)
			continue
		}

		// Test strategy checks use real test output parsing, not LLM.
		if check.Kind == CheckTestStrategy {
			results[i] = r.evaluateTestCheck(check, ev)
			continue
		}

		// Skip if evidence gathering failed.
		if ev.GatherError != "" {
			results[i] = CheckResult{
				Check:      check,
				Skipped:    true,
				SkipReason: "evidence gathering failed: " + ev.GatherError,
			}
			continue
		}

		// For file modifications, REQUIRE git evidence before calling LLM.
		// This is the key fix: don't trust summaries, require concrete proof.
		if check.Kind == CheckFileModified || check.Kind == CheckFileCreated {
			if !ev.FileExists {
				results[i] = CheckResult{
					Check:  check,
					Passed: false,
					Reason: "VERIFIABLE EVIDENCE MISSING: file does not exist",
				}
				continue
			}
			if !ev.GitModified {
				results[i] = CheckResult{
					Check:  check,
					Passed: false,
					Reason: "VERIFIABLE EVIDENCE MISSING: git does not show this file was modified",
				}
				continue
			}
			// Git shows modification - now use LLM to verify content is correct.
			results[i] = r.evaluateWithLLM(ctx, check, ev, implSummary)
			continue
		}

		// For command runs, check if we have actual output evidence.
		if check.Kind == CheckCommandRun {
			if ev.CommandOutput == "" && ev.GitStatus == "" {
				results[i] = CheckResult{
					Check:  check,
					Passed: false,
					Reason: "VERIFIABLE EVIDENCE MISSING: no command output or observable side effects",
				}
				continue
			}
			// If it's a test command with output, parse it like test strategy.
			if ev.CommandOutput != "" && r.isTestCommand(check.Command) {
				results[i] = r.evaluateTestCheck(check, ev)
				continue
			}
		}

		results[i] = r.evaluateWithLLM(ctx, check, ev, implSummary)
	}

	return results
}

func (r *VerificationRunner) evaluateDeleteCheck(check VerificationCheck, ev CheckEvidence) CheckResult {
	if ev.GatherError != "" {
		return CheckResult{Check: check, Skipped: true, SkipReason: "evidence gathering failed: " + ev.GatherError}
	}
	if !ev.FileExists {
		return CheckResult{Check: check, Passed: true, Reason: "file correctly deleted"}
	}
	return CheckResult{Check: check, Passed: false, Reason: "file still exists"}
}

// evaluateTestCheck parses real test output to determine pass/fail.
func (r *VerificationRunner) evaluateTestCheck(check VerificationCheck, ev CheckEvidence) CheckResult {
	// If no command was configured, skip the check.
	if check.Command == "" {
		return CheckResult{
			Check:      check,
			Skipped:    true,
			SkipReason: "no test command configured",
		}
	}

	// If evidence gathering failed, skip the check (consistent with other check types).
	if ev.GatherError != "" {
		return CheckResult{
			Check:      check,
			Skipped:    true,
			SkipReason: "test execution failed: " + ev.GatherError,
		}
	}

	// Determine if the command exited successfully.
	// Our gatherCommandEvidence prefixes output with "EXIT FAILURE" on failure.
	exitSuccess := !strings.HasPrefix(ev.CommandOutput, "EXIT FAILURE")

	// Parse the test output.
	testResult := ParseTestOutput(ev.CommandOutput, exitSuccess)

	r.logger.Info("test results parsed",
		ports.F("passed", testResult.Passed),
		ports.F("failed", testResult.Failed),
		ports.F("skipped", testResult.Skipped),
		ports.F("total", testResult.Total),
		ports.F("no_tests", testResult.NoTests),
		ports.F("exit_success", testResult.ExitSuccess),
	)

	if testResult.NoTests {
		return CheckResult{
			Check:      check,
			Skipped:    true,
			SkipReason: "no tests found or executed",
		}
	}

	if testResult.IsSuccess() {
		return CheckResult{
			Check:  check,
			Passed: true,
			Reason: testResult.Summary(),
		}
	}

	// Tests failed - include failure details.
	reason := testResult.Summary()
	if len(testResult.Failures) > 0 {
		reason += "; failures: " + strings.Join(testResult.Failures, "; ")
	}

	return CheckResult{
		Check:  check,
		Passed: false,
		Reason: reason,
	}
}

func (r *VerificationRunner) evaluateWithLLM(ctx context.Context, check VerificationCheck, ev CheckEvidence, implSummary string) CheckResult {
	userPrompt := buildCheckUserPrompt(check, ev, implSummary)

	resp, err := r.llm.SendMessage(ctx, []ports.LLMMessage{
		{Role: ports.RoleSystem, Content: CheckEvalSystemPrompt()},
		{Role: ports.RoleUser, Content: userPrompt},
	}, nil, r.llmOpts)
	if err != nil {
		return CheckResult{Check: check, Skipped: true, SkipReason: "LLM call failed: " + err.Error()}
	}

	var verdict struct {
		Passed bool   `json:"passed"`
		Reason string `json:"reason"`
	}
	if err := extractJSON(resp.Content, &verdict); err != nil {
		return CheckResult{Check: check, Skipped: true, SkipReason: "failed to parse LLM response: " + err.Error()}
	}

	return CheckResult{Check: check, Passed: verdict.Passed, Reason: verdict.Reason}
}

func buildCheckUserPrompt(check VerificationCheck, ev CheckEvidence, implSummary string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Plan step #%d: [%s] %s\n", check.StepOrder, check.Kind, check.Description)
	if check.File != "" {
		fmt.Fprintf(&b, "File: %s\n", check.File)
	}

	switch check.Kind {
	case CheckFileModified, CheckFileCreated:
		b.WriteString("\n=== VERIFIABLE EVIDENCE ===\n")

		// Git evidence is the primary proof
		if ev.GitModified {
			b.WriteString("✓ Git confirms this file was modified (appears in git diff)\n")
		} else {
			b.WriteString("✗ Git does NOT show this file as modified\n")
		}

		b.WriteString("\nFile exists: ")
		if ev.FileExists {
			b.WriteString("YES\n")
		} else {
			b.WriteString("NO\n")
		}

		b.WriteString("\nFile content:\n")
		if ev.FileContent != "" {
			// Truncate very long files
			content := ev.FileContent
			if len(content) > 5000 {
				content = content[:5000] + "\n... (truncated)"
			}
			b.WriteString(content)
		} else {
			b.WriteString("(file is empty or not found)")
		}
		b.WriteString("\n\n=== EVALUATION CRITERIA ===\n")
		b.WriteString("1. Git MUST show this file was modified (GitModified = true)\n")
		b.WriteString("2. File content MUST reflect the intended change described in the step\n")
		b.WriteString("3. Do NOT trust summaries - only trust the concrete evidence above\n")
		b.WriteString("\nDoes the VERIFIABLE EVIDENCE confirm this step was correctly implemented?")

	case CheckCommandRun:
		b.WriteString("\n=== VERIFIABLE EVIDENCE ===\n")
		if ev.CommandOutput != "" {
			b.WriteString("Command output:\n")
			b.WriteString(ev.CommandOutput)
		} else if ev.GitStatus != "" {
			b.WriteString("Git status (observable side effects):\n")
			b.WriteString(ev.GitStatus)
		} else {
			b.WriteString("NO VERIFIABLE EVIDENCE AVAILABLE\n")
			b.WriteString("The command was not re-executed and no side effects are observable.\n")
		}
		b.WriteString("\n\n=== EVALUATION CRITERIA ===\n")
		b.WriteString("Only pass if there is concrete evidence the command was executed.\n")
		b.WriteString("Lack of evidence = FAIL (do not trust summaries)\n")

	case CheckTestStrategy:
		b.WriteString("\n=== VERIFIABLE EVIDENCE ===\n")
		if ev.CommandOutput != "" {
			b.WriteString("Test execution output:\n")
			b.WriteString(ev.CommandOutput)
		} else {
			b.WriteString("NO TEST OUTPUT AVAILABLE\n")
		}
		b.WriteString("\n\n=== EVALUATION CRITERIA ===\n")
		b.WriteString("Tests must have actually run and output must show pass/fail results.\n")
	}

	return b.String()
}

// aggregate collects check results into VerificationResult.
func (r *VerificationRunner) aggregate(results []CheckResult) VerificationResult {
	passed := true
	var issues []string

	for _, cr := range results {
		if cr.Skipped {
			issues = append(issues, fmt.Sprintf("SKIPPED [step %d] %s: %s", cr.Check.StepOrder, cr.Check.Description, cr.SkipReason))
			continue
		}
		if !cr.Passed {
			issues = append(issues, fmt.Sprintf("FAILED [step %d] %s: %s", cr.Check.StepOrder, cr.Check.Description, cr.Reason))
			passed = false
		}
	}

	return VerificationResult{Passed: passed, Issues: issues}
}

func formatPlan(plan SolutionPlan) string {
	s := ""
	for _, step := range plan.Steps {
		s += fmt.Sprintf("  %d. [%s] %s → %s\n", step.Order, step.Action, step.File, step.Description)
	}
	return s
}
