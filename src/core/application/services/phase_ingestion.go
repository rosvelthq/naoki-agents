package services

import (
	"context"
	"fmt"

	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
)

// PhaseIngestionResult holds the output of the ingestion phase.
type PhaseIngestionResult struct {
	IssueContext issue.IssueContext
	ShouldReturn bool
	ReturnReason string
}

// RunIngestion parses a raw issue into a structured IssueContext.
// If the issue is ambiguous or underspecified, ShouldReturn is set to true.
func RunIngestion(
	ctx context.Context,
	iss issue.Issue,
	llm ports.LLMClient,
	logger ports.Logger,
	config PhaseConfig,
	models map[agent.ModelTier]string,
) (PhaseIngestionResult, error) {
	logger.Info("starting ingestion phase")

	// Check for obviously incomplete issues
	if iss.Title == "" || iss.Description == "" {
		return PhaseIngestionResult{
			ShouldReturn: true,
			ReturnReason: "issue is missing title or description",
		}, nil
	}

	if !iss.IsProcessable() {
		return PhaseIngestionResult{
			ShouldReturn: true,
			ReturnReason: "issue is not processable (missing assignee, title, or description)",
		}, nil
	}

	// Build IssueContext from issue fields
	ic := issue.IssueContext{
		Objective: iss.Title,
		Context:   iss.Description,
		RawIssue:  &iss,
	}

	// Use LLM for ambiguous descriptions to extract structured context
	prompt := fmt.Sprintf(
		"Analyze this issue and extract structured information.\n\n"+
			"Title: %s\n"+
			"Description: %s\n\n"+
			"Respond with:\n"+
			"1. OBJECTIVE: A clear one-sentence objective\n"+
			"2. CONTEXT: Key background information\n"+
			"3. FILES: Comma-separated list of likely relevant files (or 'unknown')\n"+
			"4. CONSTRAINTS: Any constraints or requirements mentioned\n"+
			"5. AMBIGUOUS: yes/no — is this issue too vague to act on?\n"+
			"6. AMBIGUITY_REASON: If ambiguous, explain why",
		iss.Title, iss.Description,
	)

	model := models[config.ModelTier]
	messages := []ports.LLMMessage{
		{Role: ports.RoleUser, Content: prompt},
	}

	llmCtx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()

	resp, err := llm.SendMessage(llmCtx, messages, nil, ports.LLMOptions{Model: model})
	if err != nil {
		// If LLM fails, fall back to basic parsing
		logger.Warn("LLM call failed during ingestion, using basic parsing", ports.F("error", err.Error()))
		return PhaseIngestionResult{IssueContext: ic}, nil
	}

	// Parse the LLM response — for now, use the raw content to enrich context
	// The LLM response enriches but doesn't replace the basic parsing
	ic.Context = iss.Description + "\n\n[LLM Analysis]\n" + resp.Content

	// Add comments context if available
	if len(iss.Comments) > 0 {
		for _, c := range iss.Comments {
			ic.Context += fmt.Sprintf("\n[Comment by %s]: %s", c.Author, c.Body)
		}
	}

	return PhaseIngestionResult{IssueContext: ic}, nil
}
