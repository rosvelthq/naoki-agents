package muttsu1

import (
	"context"
	"fmt"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

type ExplorationRunner struct {
	agentPhaseRunner
}

func NewExplorationRunner(agent *AgentRunner, tools output.ToolProvider, logger output.Logger, config PhaseConfig, llmOpts ports.LLMOptions) *ExplorationRunner {
	return &ExplorationRunner{agentPhaseRunner{agent: agent, tools: tools, logger: logger, config: config, llmOpts: llmOpts}}
}

func (r *ExplorationRunner) Run(ctx context.Context, issCtx issue.IssueContext) (ExplorationNotes, error) {
	r.logger.Info("starting exploration phase")

	systemPrompt := ExplorationSystemPrompt()

	userPrompt := fmt.Sprintf("Issue objective: %s\nContext: %s\n", issCtx.Objective, issCtx.Context)
	if len(issCtx.RelevantFiles) > 0 {
		userPrompt += fmt.Sprintf("Suggested starting files: %v\n", issCtx.RelevantFiles)
	}

	tools := r.config.FilterTools(r.tools.ListTools())

	result, err := r.agent.Run(ctx, systemPrompt, userPrompt, tools, r.llmOpts)
	if err != nil {
		return ExplorationNotes{}, fmt.Errorf("exploration phase: %w", err)
	}

	notes, err := parseExplorationNotes(result.Content)
	if err != nil {
		r.logger.Warn("failed to parse structured exploration notes, using raw output",
			ports.F("error", err.Error()),
		)
		return ExplorationNotes{
			Observations: []string{result.Content},
		}, nil
	}

	return notes, nil
}

func parseExplorationNotes(content string) (ExplorationNotes, error) {
	var notes ExplorationNotes
	if err := extractJSON(content, &notes); err != nil {
		return ExplorationNotes{}, fmt.Errorf("parse exploration notes: %w", err)
	}
	return notes, nil
}
