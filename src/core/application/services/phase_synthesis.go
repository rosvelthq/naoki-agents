package services

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/application/dto"
	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
)

// RunSynthesis produces a ProblemSummary from the IssueContext and ExplorationNotes.
// This is a single LLM call with no tool loop.
func RunSynthesis(
	ctx context.Context,
	ic issue.IssueContext,
	notes dto.ExplorationNotes,
	llm ports.LLMClient,
	logger ports.Logger,
	config PhaseConfig,
	models map[agent.ModelTier]string,
) (dto.ProblemSummary, int64, error) {
	logger.Info("starting synthesis phase")

	prompt := fmt.Sprintf(
		`Synthesize the following issue and exploration findings into a structured problem summary.

Issue Objective: %s
Issue Context: %s

Exploration Findings:
- Relevant files: %v
- Dependencies: %v
- Affected parts: %v
- Observations: %v

Respond with a JSON object:
{
  "summary": "concise problem statement",
  "root_cause_hypothesis": "what you think the root cause or core challenge is",
  "files_involved": ["file1.go", "file2.go"],
  "constraints": ["constraint 1", "constraint 2"]
}`,
		ic.Objective, ic.Context,
		notes.RelevantFiles, notes.Dependencies,
		notes.AffectedParts, notes.Observations,
	)

	model := models[config.ModelTier]
	messages := []ports.LLMMessage{
		{Role: ports.RoleUser, Content: prompt},
	}

	synthCtx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()

	resp, err := llm.SendMessage(synthCtx, messages, nil, ports.LLMOptions{Model: model})
	if err != nil {
		return dto.ProblemSummary{}, 0, fmt.Errorf("synthesis phase: %w", err)
	}

	tokensUsed := int64(resp.Usage.TotalTokens)

	var summary dto.ProblemSummary
	if err := json.Unmarshal([]byte(resp.Content), &summary); err != nil {
		return dto.ProblemSummary{}, tokensUsed,
			fmt.Errorf("synthesis phase: parse response: %w", err)
	}

	return summary, tokensUsed, nil
}
