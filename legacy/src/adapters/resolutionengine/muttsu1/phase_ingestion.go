package muttsu1

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// flexibleStringSlice can unmarshal from either a JSON string or array of strings.
// This handles LLM responses that sometimes return a single string instead of an array.
type flexibleStringSlice []string

func (f *flexibleStringSlice) UnmarshalJSON(data []byte) error {
	// Try array first
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		*f = arr
		return nil
	}

	// Try single string
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		if s == "" {
			*f = []string{}
		} else {
			*f = []string{s}
		}
		return nil
	}

	// Default to empty
	*f = []string{}
	return nil
}

type ingestionResponse struct {
	Objective              string              `json:"objective"`
	Context                string              `json:"context"`
	RelevantFiles          flexibleStringSlice `json:"relevant_files"`
	Constraints            flexibleStringSlice `json:"constraints"`
	ConfidenceScore        int                 `json:"confidence_score"`
	ComplexityTier         string              `json:"complexity_tier"`
	ClarificationQuestions flexibleStringSlice `json:"clarification_questions"`
}

// llmReturnPrefix is the string prefix the LLM uses to signal an issue should be returned.
const llmReturnPrefix = "RETURN:"

type IngestionRunner struct {
	llmPhaseRunner
}

func NewIngestionRunner(llm output.LLMClient, logger output.Logger, config PhaseConfig, llmOpts ports.LLMOptions) *IngestionRunner {
	return &IngestionRunner{llmPhaseRunner{llm: llm, logger: logger, config: config, llmOpts: llmOpts}}
}

func (r *IngestionRunner) Run(ctx context.Context, iss issue.Issue) (issue.IssueContext, error) {
	r.logger.Info("starting ingestion phase", ports.F("issue_id", iss.ExternalID))

	if missing := iss.MissingFields(); len(missing) > 0 {
		return issue.IssueContext{}, fmt.Errorf("%w: issue %s is missing required fields: %s", ports.ErrIssueReturned, iss.ExternalID, strings.Join(missing, ", "))
	}

	parsed, err := r.parseWithLLM(ctx, iss)
	if err != nil {
		r.logger.Warn("LLM-assisted ingestion failed, using deterministic fallback",
			ports.F("error", err.Error()),
		)
		issCtx := issue.IssueContext{
			Objective:       iss.Title,
			Context:         iss.Description,
			RelevantFiles:   []string{},
			Constraints:     []string{},
			RawIssue:        &iss,
			ConfidenceScore: 70,
			ComplexityTier:  job.ComplexityStandard,
		}
		for _, c := range iss.Comments {
			issCtx.Context += "\n\n[Comment by " + c.Author + "]: " + c.Body
		}
		return issCtx, nil
	}

	for _, c := range iss.Comments {
		parsed.Context += "\n\n[Comment by " + c.Author + "]: " + c.Body
	}

	return parsed, nil
}

func (r *IngestionRunner) parseWithLLM(ctx context.Context, iss issue.Issue) (issue.IssueContext, error) {
	prompt := fmt.Sprintf(
		"Parse the following issue into structured fields and assess its clarity.\n\n"+
			"Title: %s\n\nDescription:\n%s",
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
		return issue.IssueContext{}, fmt.Errorf("%w: %s", ports.ErrIssueReturned, strings.TrimPrefix(resp.Content, llmReturnPrefix))
	}

	var parsed ingestionResponse
	if err := json.Unmarshal([]byte(resp.Content), &parsed); err != nil {
		r.logger.Warn("failed to parse ingestion JSON, using fallback",
			ports.F("error", err.Error()),
			ports.F("response", resp.Content),
		)
		return issue.IssueContext{
			Objective:       iss.Title,
			Context:         iss.Description,
			RelevantFiles:   []string{},
			Constraints:     []string{},
			RawIssue:        &iss,
			ConfidenceScore: 70,
			ComplexityTier:  job.ComplexityStandard,
		}, nil
	}

	return issue.IssueContext{
		Objective:              parsed.Objective,
		Context:                parsed.Context,
		RelevantFiles:          parsed.RelevantFiles,
		Constraints:            parsed.Constraints,
		RawIssue:               &iss,
		ConfidenceScore:        parsed.ConfidenceScore,
		ComplexityTier:         parseComplexityTier(parsed.ComplexityTier),
		ClarificationQuestions: parsed.ClarificationQuestions,
	}, nil
}

func parseComplexityTier(tier string) job.ComplexityTier {
	switch strings.ToLower(tier) {
	case "simple":
		return job.ComplexitySimple
	case "complex":
		return job.ComplexityComplex
	default:
		return job.ComplexityStandard
	}
}
