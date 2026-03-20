package usecases

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

type ProcessIssue struct {
	engine   ports.ResolutionEngine
	jobQueue  ports.JobQueue
	workspace ports.WorkspaceManager
	tracker   ports.IssueTracker
	logger    ports.Logger
	newTools  func(root string) (ports.ToolProvider, error)
}

func NewProcessIssue(
	engine ports.ResolutionEngine,
	jobQueue ports.JobQueue,
	workspace ports.WorkspaceManager,
	tracker ports.IssueTracker,
	logger ports.Logger,
	newTools func(root string) (ports.ToolProvider, error),
) *ProcessIssue {
	return &ProcessIssue{
		engine:   engine,
		jobQueue:  jobQueue,
		workspace: workspace,
		tracker:   tracker,
		logger:    logger,
		newTools:  newTools,
	}
}

func (uc *ProcessIssue) Execute(ctx context.Context, j *job.Job) error {
	logger := uc.logger.WithJob(j.ID)

	logger.Info("processing issue", ports.F("issue_id", j.IssueID))

	if err := uc.tracker.UpdateStatus(ctx, j.IssueID, issue.StatusInProgress); err != nil {
		logger.Error("failed to update issue status to in_progress", ports.F("error", err.Error()))
	}

	iss, err := uc.tracker.GetIssue(ctx, j.IssueID)
	if err != nil {
		return uc.handleFailure(ctx, j, fmt.Errorf("fetch issue: %w", err))
	}

	branchName := fmt.Sprintf("naoki/%s", j.IssueID)
	workspacePath, err := uc.workspace.CreateWorktree(ctx, j.IssueID, branchName)
	if err != nil {
		return uc.handleFailure(ctx, j, fmt.Errorf("create worktree: %w", err))
	}
	defer func() {
		if cleanErr := uc.workspace.CleanupWorktree(ctx, j.IssueID); cleanErr != nil {
			logger.Error("failed to cleanup worktree", ports.F("error", cleanErr.Error()))
		}
	}()

	tools, err := uc.newTools(workspacePath)
	if err != nil {
		return uc.handleFailure(ctx, j, fmt.Errorf("create tools for worktree: %w", err))
	}

	issCtx := issue.IssueContext{
		Objective: iss.Title,
		Context:   iss.Description,
		RawIssue:  &iss,
	}

	result, err := uc.engine.Run(ctx, j, issCtx, tools)
	if err != nil {
		if errors.Is(err, ports.ErrIssueReturned) {
			return uc.handleReturn(ctx, j, err)
		}
		return uc.handleFailure(ctx, j, fmt.Errorf("pipeline: %w", err))
	}

	if result.Status == job.StatusCompleted {
		if commitErr := uc.workspace.CommitChanges(ctx, workspacePath, fmt.Sprintf("fix: %s", iss.Title)); commitErr != nil {
			return uc.handleFailure(ctx, j, fmt.Errorf("commit: %w", commitErr))
		}

		prURL, prErr := uc.workspace.CreatePR(ctx, workspacePath, iss.Title, fmt.Sprintf("Resolves %s", j.IssueID))
		if prErr != nil {
			return uc.handleFailure(ctx, j, fmt.Errorf("create PR: %w", prErr))
		}
		logger.Info("PR created", ports.F("url", prURL))

		if completeErr := j.Complete(); completeErr != nil {
			return fmt.Errorf("mark job completed: %w", completeErr)
		}

		if statusErr := uc.tracker.UpdateStatus(ctx, j.IssueID, issue.StatusDone); statusErr != nil {
			logger.Error("failed to update issue status to done", ports.F("error", statusErr.Error()))
		}
	}

	return uc.jobQueue.Update(ctx, j)
}

func (uc *ProcessIssue) handleReturn(ctx context.Context, j *job.Job, err error) error {
	uc.logger.WithJob(j.ID).Info("issue returned", ports.F("reason", err.Error()))

	if commentErr := uc.tracker.AddComment(ctx, j.IssueID, "Returned: "+err.Error()); commentErr != nil {
		uc.logger.WithJob(j.ID).Error("failed to add return comment", ports.F("error", commentErr.Error()))
	}

	if returnErr := j.Return(err.Error()); returnErr != nil {
		return fmt.Errorf("mark job returned: %w (original: %v)", returnErr, err)
	}

	if updateErr := uc.jobQueue.Update(ctx, j); updateErr != nil {
		return fmt.Errorf("update returned job: %w", updateErr)
	}

	return nil
}

func (uc *ProcessIssue) handleFailure(ctx context.Context, j *job.Job, err error) error {
	uc.logger.WithJob(j.ID).Error("job failed", ports.F("error", err.Error()))

	if failErr := j.Fail(err.Error()); failErr != nil {
		return fmt.Errorf("mark job failed: %w (original: %v)", failErr, err)
	}

	if updateErr := uc.jobQueue.Update(ctx, j); updateErr != nil {
		return fmt.Errorf("update failed job: %w (original: %v)", updateErr, err)
	}

	return err
}
