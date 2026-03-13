package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
)

var ErrIssueReturned = errors.New("issue should be returned to the author")

// llmReturnPrefix is the string prefix the LLM uses to signal an issue should be returned.
const llmReturnPrefix = "RETURN:"

type IngestionRunner struct {
	llmPhaseRunner
}

func NewIngestionRunner(llm ports.LLMClient, logger ports.Logger, config PhaseConfig, llmOpts ports.LLMOptions) *IngestionRunner {
	return &IngestionRunner{llmPhaseRunner{llm: llm, logger: logger, config: config, llmOpts: llmOpts}}
}

func (r *IngestionRunner) Run(ctx context.Context, iss issue.Issue) (issue.IssueContext, error) {
	r.logger.Info("starting ingestion phase", ports.F("issue_id", iss.ExternalID))

	if !iss.IsProcessable() {
		return issue.IssueContext{}, fmt.Errorf("%w: issue %s has missing required fields", ErrIssueReturned, iss.ExternalID)
	}

	issCtx := issue.IssueContext{
		Objective:     iss.Title,
		Context:       iss.Description,
		RelevantFiles: []string{},
		Constraints:   []string{},
		RawIssue:      &iss,
	}

	for _, c := range iss.Comments {
		issCtx.Context += "\n\n[Comment by " + c.Author + "]: " + c.Body
	}

	// For long/ambiguous descriptions, use LLM to extract structure
	if len(iss.Description) > 500 {
		parsed, err := r.parseWithLLM(ctx, iss)
		if err != nil {
			r.logger.Warn("LLM-assisted ingestion failed, using deterministic fallback",
				ports.F("error", err.Error()),
			)
			return issCtx, nil
		}
		return parsed, nil
	}

	return issCtx, nil
}

func (r *IngestionRunner) parseWithLLM(ctx context.Context, iss issue.Issue) (issue.IssueContext, error) {
	prompt := fmt.Sprintf(
		"Parse the following issue into structured fields.\n\n"+
			"Title: %s\nDescription: %s\n\n"+
			"Extract:\n- A clear one-sentence objective\n- Context and background\n"+
			"- Any mentioned file paths\n- Any constraints or requirements\n\n"+
			"If the issue is too ambiguous to act on, respond with "+llmReturnPrefix+" followed by an explanation.",
		iss.Title, iss.Description,
	)

	resp, err := r.llm.SendMessage(ctx, []ports.LLMMessage{
		{Role: ports.RoleSystem, Content: IngestionSystemPrompt()},
		{Role: ports.RoleUser, Content: prompt},
	}, nil, r.llmOpts)
	if err != nil {
		return issue.IssueContext{}, fmt.Errorf("ingestion LLM call: %w", err)
	}

	if strings.HasPrefix(resp.Content, llmReturnPrefix) {
		return issue.IssueContext{}, fmt.Errorf("%w: %s", ErrIssueReturned, strings.TrimPrefix(resp.Content, llmReturnPrefix))
	}

	return issue.IssueContext{
		Objective:     iss.Title,
		Context:       resp.Content,
		RelevantFiles: []string{},
		Constraints:   []string{},
		RawIssue:      &iss,
	}, nil
}
