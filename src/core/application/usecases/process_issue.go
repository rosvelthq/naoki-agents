package usecases

import (
	"context"
	"fmt"

	"naokiagents/core/application/services"
	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

// ProcessIssue orchestrates the full issue processing flow:
// fetch issue, create worktree, run pipeline, handle outcomes, cleanup.
type ProcessIssue struct {
	pipeline  *services.Pipeline
	queue     ports.JobQueue
	workspace ports.WorkspaceManager
	tracker   ports.IssueTracker
	logger    ports.Logger
	agentCfg  agent.Config
}

// NewProcessIssue creates a new ProcessIssue use case.
func NewProcessIssue(
	pipeline *services.Pipeline,
	queue ports.JobQueue,
	workspace ports.WorkspaceManager,
	tracker ports.IssueTracker,
	logger ports.Logger,
	agentCfg agent.Config,
) *ProcessIssue {
	return &ProcessIssue{
		pipeline:  pipeline,
		queue:     queue,
		workspace: workspace,
		tracker:   tracker,
		logger:    logger,
		agentCfg:  agentCfg,
	}
}

// Execute processes a single job through the full pipeline.
func (pi *ProcessIssue) Execute(ctx context.Context, j *job.Job) error {
	logger := pi.logger.WithJob(j.ID)

	// Start the job
	if err := j.Start(); err != nil {
		return fmt.Errorf("start job: %w", err)
	}
	if err := pi.queue.Update(ctx, j); err != nil {
		return fmt.Errorf("update job after start: %w", err)
	}

	// Fetch the issue
	iss, err := pi.tracker.GetIssue(ctx, j.IssueID)
	if err != nil {
		return pi.failJob(ctx, j, logger, fmt.Sprintf("fetch issue: %v", err))
	}

	// Create worktree
	branchName := fmt.Sprintf("naoki/%s", j.IssueID)
	workspacePath, err := pi.workspace.CreateWorktree(ctx, j.IssueID, branchName)
	if err != nil {
		return pi.failJob(ctx, j, logger, fmt.Sprintf("create worktree: %v", err))
	}
	defer func() {
		if cleanupErr := pi.workspace.CleanupWorktree(ctx, j.IssueID); cleanupErr != nil {
			logger.Error("failed to cleanup worktree", ports.F("error", cleanupErr.Error()))
		}
	}()

	// Run the pipeline
	result, err := pi.pipeline.Run(ctx, j, iss)
	if err != nil {
		// Check if it was a "return" (ambiguous issue)
		if j.Status == job.StatusReturned {
			logger.Info("issue returned", ports.F("reason", *j.Error))
			if commentErr := pi.tracker.AddComment(ctx, j.IssueID, "Issue returned: "+*j.Error); commentErr != nil {
				logger.Error("failed to add return comment", ports.F("error", commentErr.Error()))
			}
			return pi.queue.Update(ctx, j)
		}

		// Regular failure
		return pi.failJobWithRetry(ctx, j, logger, err.Error())
	}

	// Success — commit, create PR, complete
	commitMsg := fmt.Sprintf("feat: resolve %s\n\n%s", j.IssueID, iss.Title)
	if err := pi.workspace.CommitChanges(ctx, workspacePath, commitMsg); err != nil {
		return pi.failJob(ctx, j, logger, fmt.Sprintf("commit changes: %v", err))
	}

	prTitle := fmt.Sprintf("fix: %s", iss.Title)
	prBody := fmt.Sprintf("Resolves %s\n\nAutomated by Naoki agent.", j.IssueID)
	prURL, err := pi.workspace.CreatePR(ctx, workspacePath, prTitle, prBody)
	if err != nil {
		return pi.failJob(ctx, j, logger, fmt.Sprintf("create PR: %v", err))
	}

	result.PRUrl = prURL
	result.BranchName = branchName

	if err := j.Complete(); err != nil {
		return fmt.Errorf("complete job: %w", err)
	}

	logger.Info("job completed successfully",
		ports.F("pr_url", prURL),
		ports.F("tokens_used", result.TokensUsed))

	return pi.queue.Update(ctx, j)
}

func (pi *ProcessIssue) failJob(ctx context.Context, j *job.Job, logger ports.Logger, reason string) error {
	logger.Error("job failed", ports.F("reason", reason))
	if err := j.Fail(reason); err != nil {
		return fmt.Errorf("fail job: %w", err)
	}
	return pi.queue.Update(ctx, j)
}

func (pi *ProcessIssue) failJobWithRetry(ctx context.Context, j *job.Job, logger ports.Logger, reason string) error {
	logger.Error("job failed", ports.F("reason", reason))
	if err := j.Fail(reason); err != nil {
		return fmt.Errorf("fail job: %w", err)
	}

	// Attempt retry if under max
	if j.RetryCount < pi.agentCfg.MaxJobRetries {
		j.Checkpoint = nil // clear stale checkpoint so the retry starts fresh
		if err := j.Retry(pi.agentCfg.MaxJobRetries); err == nil {
			logger.Info("job scheduled for retry", ports.F("retry_count", j.RetryCount))
		}
	}

	return pi.queue.Update(ctx, j)
}
