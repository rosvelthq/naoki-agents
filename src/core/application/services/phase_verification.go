package services

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/application/dto"
	"naokiagents/core/domain/tool"
)

// RunVerification reviews the implementation against the plan and runs tests.
// Returns a VerificationResult indicating whether changes are acceptable.
func RunVerification(
	ctx context.Context,
	plan dto.SolutionPlan,
	runner *AgentRunner,
	tools []tool.Tool,
	config PhaseConfig,
) (dto.VerificationResult, int64, error) {
	systemPrompt := config.SystemPrompt
	if systemPrompt == "" {
		systemPrompt = `You are a code verification agent. Review the changes made against the original plan.

RULES:
- Use tools to read the git diff and inspect changed files.
- If a test strategy is specified, run the tests.
- Verify that each plan step was properly implemented.
- Check for obvious bugs, missing error handling, or deviations from the plan.

When done, respond with a JSON object:
{
  "passed": true/false,
  "issues": ["issue 1", "issue 2"],
  "suggestions": ["suggestion 1"]
}`
	}

	userPrompt := fmt.Sprintf(
		"Verify the implementation against this plan:\n\nSteps: %d\nTest strategy: %s\n\n"+
			"Review the git diff and run any specified tests.",
		len(plan.Steps), plan.TestStrategy,
	)

	result, err := runner.Run(ctx, systemPrompt, userPrompt, tools, config.ModelTier)
	if err != nil {
		return dto.VerificationResult{}, result.TokensUsed,
			fmt.Errorf("verification phase: %w", err)
	}

	var vr dto.VerificationResult
	if err := json.Unmarshal([]byte(result.Content), &vr); err != nil {
		// If parsing fails, treat as failed verification
		return dto.VerificationResult{
			Passed: false,
			Issues: []string{"failed to parse verification result: " + result.Content},
		}, result.TokensUsed, nil
	}

	return vr, result.TokensUsed, nil
}
