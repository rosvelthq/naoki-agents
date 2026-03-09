package services

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/application/dto"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/tool"
)

// RunExploration runs the exploration phase using the agent runner with
// read-only tools. The model observes the codebase without proposing solutions.
func RunExploration(
	ctx context.Context,
	ic issue.IssueContext,
	runner *AgentRunner,
	tools []tool.Tool,
	config PhaseConfig,
) (dto.ExplorationNotes, int64, error) {
	systemPrompt := config.SystemPrompt
	if systemPrompt == "" {
		systemPrompt = `You are a code exploration agent. Your job is to understand the codebase relevant to the given issue.

RULES:
- Only OBSERVE and REPORT. Do NOT propose solutions or make changes.
- Use the available tools to read files, list directories, and search code.
- Focus on understanding: relevant files, dependencies, affected parts, and key observations.

When you have gathered enough information, respond with a JSON object:
{
  "relevant_files": ["file1.go", "file2.go"],
  "dependencies": ["package1", "package2"],
  "affected_parts": ["component1", "component2"],
  "observations": ["observation 1", "observation 2"]
}`
	}

	userPrompt := fmt.Sprintf(
		"Explore the codebase to understand this issue:\n\nObjective: %s\nContext: %s",
		ic.Objective, ic.Context,
	)

	if len(ic.RelevantFiles) > 0 {
		userPrompt += fmt.Sprintf("\nSuggested files to start with: %v", ic.RelevantFiles)
	}

	result, err := runner.Run(ctx, systemPrompt, userPrompt, tools, config.ModelTier)
	if err != nil {
		return dto.ExplorationNotes{}, result.TokensUsed, fmt.Errorf("exploration phase: %w", err)
	}

	var notes dto.ExplorationNotes
	if err := json.Unmarshal([]byte(result.Content), &notes); err != nil {
		// If JSON parsing fails, store raw content as an observation
		notes.Observations = []string{result.Content}
	}

	return notes, result.TokensUsed, nil
}
