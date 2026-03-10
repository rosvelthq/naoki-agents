package services

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/application/dto"
	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
)

type ExplorationRunner struct {
	agent   *AgentRunner
	tools   ports.ToolProvider
	logger  ports.Logger
	config  PhaseConfig
	llmOpts ports.LLMOptions
}

func NewExplorationRunner(agent *AgentRunner, tools ports.ToolProvider, logger ports.Logger, config PhaseConfig, llmOpts ports.LLMOptions) *ExplorationRunner {
	return &ExplorationRunner{agent: agent, tools: tools, logger: logger, config: config, llmOpts: llmOpts}
}

func (r *ExplorationRunner) Run(ctx context.Context, issCtx issue.IssueContext) (dto.ExplorationNotes, error) {
	r.logger.Info("starting exploration phase")

	systemPrompt := ExplorationSystemPrompt()

	userPrompt := fmt.Sprintf("Issue objective: %s\nContext: %s\n", issCtx.Objective, issCtx.Context)
	if len(issCtx.RelevantFiles) > 0 {
		userPrompt += fmt.Sprintf("Suggested starting files: %v\n", issCtx.RelevantFiles)
	}

	tools := r.config.FilterTools(r.tools.ListTools())

	result, err := r.agent.Run(ctx, systemPrompt, userPrompt, tools, r.llmOpts)
	if err != nil {
		return dto.ExplorationNotes{}, fmt.Errorf("exploration phase: %w", err)
	}

	notes, err := parseExplorationNotes(result.Content)
	if err != nil {
		r.logger.Warn("failed to parse structured exploration notes, using raw output",
			ports.F("error", err.Error()),
		)
		return dto.ExplorationNotes{
			Observations: []string{result.Content},
		}, nil
	}

	return notes, nil
}

func parseExplorationNotes(content string) (dto.ExplorationNotes, error) {
	var notes dto.ExplorationNotes
	if err := json.Unmarshal([]byte(content), &notes); err != nil {
		return dto.ExplorationNotes{}, fmt.Errorf("parse exploration notes: %w", err)
	}
	return notes, nil
}
