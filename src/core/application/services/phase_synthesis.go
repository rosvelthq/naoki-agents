package services

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/application/dto"
	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
)

type SynthesisRunner struct {
	llm     ports.LLMClient
	logger  ports.Logger
	config  PhaseConfig
	llmOpts ports.LLMOptions
}

func NewSynthesisRunner(llm ports.LLMClient, logger ports.Logger, config PhaseConfig, llmOpts ports.LLMOptions) *SynthesisRunner {
	return &SynthesisRunner{llm: llm, logger: logger, config: config, llmOpts: llmOpts}
}

func (r *SynthesisRunner) Run(ctx context.Context, issCtx issue.IssueContext, notes dto.ExplorationNotes) (dto.ProblemSummary, error) {
	r.logger.Info("starting synthesis phase")

	systemPrompt := SynthesisSystemPrompt()

	userPrompt := fmt.Sprintf(
		"Issue: %s\nContext: %s\n\nExploration findings:\n- Relevant files: %v\n- Dependencies: %v\n- Affected parts: %v\n- Observations: %v",
		issCtx.Objective, issCtx.Context,
		notes.RelevantFiles, notes.Dependencies,
		notes.AffectedParts, notes.Observations,
	)

	resp, err := r.llm.SendMessage(ctx, []ports.LLMMessage{
		{Role: ports.RoleSystem, Content: systemPrompt},
		{Role: ports.RoleUser, Content: userPrompt},
	}, nil, r.llmOpts)
	if err != nil {
		return dto.ProblemSummary{}, fmt.Errorf("synthesis LLM call: %w", err)
	}

	summary, err := parseProblemSummary(resp.Content)
	if err != nil {
		r.logger.Warn("failed to parse structured problem summary, using raw output",
			ports.F("error", err.Error()),
		)
		return dto.ProblemSummary{
			Summary:       resp.Content,
			FilesInvolved: notes.RelevantFiles,
		}, nil
	}

	return summary, nil
}

func parseProblemSummary(content string) (dto.ProblemSummary, error) {
	var summary dto.ProblemSummary
	if err := json.Unmarshal([]byte(content), &summary); err != nil {
		return dto.ProblemSummary{}, fmt.Errorf("parse problem summary: %w", err)
	}
	return summary, nil
}
