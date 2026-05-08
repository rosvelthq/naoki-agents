// Package process runs the LLM-backed code review for a CODE_REVIEW job.
// It fetches the PR diff, asks the model to classify findings, computes a
// confidence score, and derives a verdict.
//
// VCS routing (installation, repo, PR number) comes directly from the job
// payload — no workspace-outcome or repository lookups are needed. Ticket
// context is fetched only when TicketID is non-empty (absent for webhook-
// triggered reviews).
//
// Dependency chain:
//
//	VCSProviderRegistry.ForInstallation(installationID)
//	  → VCSProvider
//	VCSProvider.ListPRFiles(owner, repo, prNumber)
//	  → []PRFile{Filename, Patch}
//	[if TicketID != ""] TicketRepository.GetByID(ticketID)
//	  → Ticket{Name, Description}
//	LLMClient.Complete(systemPrompt, userPrompt)
//	  → raw JSON → ReviewOutput
//	computeScore(output) → int
//	deriveVerdict(score, threshold) → Verdict
package process

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/ports/output"
)

// Config tunes the process use case.
type Config struct {
	// Model is the LLM model identifier passed to LLMClient.Complete.
	Model string

	// Threshold is the minimum score (inclusive) for an APPROVE verdict.
	// Default 70.
	Threshold int
}

func (c Config) threshold() int {
	if c.Threshold == 0 {
		return 70
	}
	return c.Threshold
}

// UseCase orchestrates the code-review process step.
type UseCase struct {
	vcs     output.VCSProviderRegistry
	tickets output.TicketRepository
	llm     output.LLMClient
	cfg     Config
}

var _ interfaces.UseCase[Command, Result] = (*UseCase)(nil)

// NewUseCase constructs the use case.
func NewUseCase(
	vcs output.VCSProviderRegistry,
	tickets output.TicketRepository,
	llm output.LLMClient,
	cfg Config,
) *UseCase {
	return &UseCase{vcs: vcs, tickets: tickets, llm: llm, cfg: cfg}
}

// Execute runs the full process chain and returns a scored, verdicted Result.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Result, error) {
	owner, repoName, err := splitFullName(cmd.RepoFullName)
	if err != nil {
		return Result{}, err
	}

	provider, err := u.vcs.ForInstallation(ctx, cmd.InstallationID)
	if err != nil {
		return Result{}, fmt.Errorf("resolve vcs provider for installation %s: %w", cmd.InstallationID, err)
	}

	files, err := provider.ListPRFiles(ctx, owner, repoName, cmd.PRNumber)
	if err != nil {
		return Result{}, fmt.Errorf("list PR files for %s#%d: %w", cmd.RepoFullName, cmd.PRNumber, err)
	}

	var ticketName, ticketDesc string
	if cmd.TicketID != "" {
		t, err := u.tickets.GetByID(ctx, cmd.TicketID)
		if err != nil {
			return Result{}, fmt.Errorf("get ticket %s: %w", cmd.TicketID, err)
		}
		if t != nil {
			ticketName = t.Name
			ticketDesc = t.Description
		}
	}

	messages := []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: systemPrompt},
		{Role: output.LLMRoleUser, Content: buildUserPrompt(ticketName, ticketDesc, files)},
	}
	llmResult, err := u.llm.Complete(ctx, messages, output.LLMCompleteOptions{Model: u.cfg.Model})
	if err != nil {
		return Result{}, fmt.Errorf("llm complete: %w", err)
	}

	var reviewOutput ReviewOutput
	if err := json.Unmarshal([]byte(llmResult.Content), &reviewOutput); err != nil {
		return Result{}, fmt.Errorf("parse llm response as JSON: %w (content: %.200s)", err, llmResult.Content)
	}

	score := computeScore(reviewOutput)
	verdict := deriveVerdict(score, u.cfg.threshold())

	return Result{
		TicketID:       cmd.TicketID,
		AttemptID:      cmd.AttemptID,
		PRNumber:       cmd.PRNumber,
		RepoKey:        cmd.RepoFullName,
		InstallationID: cmd.InstallationID,
		Output:         reviewOutput,
		Score:          score,
		Verdict:        verdict,
	}, nil
}

// computeScore derives a 0–100 confidence score from the review output.
// Starting score: 100. Permissive calibration — keeps the agent iterating.
func computeScore(o ReviewOutput) int {
	score := 100
	if o.LinesAdded > 500 {
		score -= 5
	}
	if o.LinesRemoved > 500 {
		score -= 3
	}
	for _, f := range o.Findings {
		switch f.Kind {
		case codereview.FindingCritical:
			score -= 15
		case codereview.FindingImprovement:
			score -= 5
		}
	}
	if !o.HasTests && hasBehaviouralChange(o) {
		score -= 5
	}
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

// hasBehaviouralChange is a heuristic: any CRITICAL or IMPROVEMENT finding
// implies the diff changes observable behaviour. If there are none, we trust
// HasTests alone — pure refactors often touch no test files.
func hasBehaviouralChange(o ReviewOutput) bool {
	for _, f := range o.Findings {
		if f.Kind == codereview.FindingCritical || f.Kind == codereview.FindingImprovement {
			return true
		}
	}
	return o.LinesAdded > 20
}

func deriveVerdict(score, threshold int) codereview.Verdict {
	if score >= threshold {
		return codereview.VerdictApprove
	}
	return codereview.VerdictReject
}

func splitFullName(full string) (owner, name string, err error) {
	for i := 0; i < len(full); i++ {
		if full[i] == '/' {
			if i == 0 || i == len(full)-1 {
				return "", "", fmt.Errorf("invalid full name %q (want owner/name)", full)
			}
			return full[:i], full[i+1:], nil
		}
	}
	return "", "", fmt.Errorf("invalid full name %q (want owner/name)", strings.TrimSpace(full))
}
