package process

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// timeNow returns the current UTC time. Extracted for testability.
var timeNow = func() time.Time { return time.Now().UTC() }

type EscalationConfig struct {
	FailuresPerTier int
}

// RepoWorktree describes a repository worktree for multi-repo tool creation.
type RepoWorktree struct {
	Path  string // worktree filesystem path
	Label string // human-readable label (e.g., "repo-name (remote-url)")
}

type ProcessIssue struct {
	engine           output.ResolutionEngine
	jobQueue         output.JobQueue
	workspace        output.WorkspaceManager
	tracker          output.IssueTracker
	internalRepo     output.InternalIssueRepository // optional; when set, reads/writes from internal store
	logger           output.Logger
	newTools         func(root string) (output.ToolProvider, error)
	escalationConfig EscalationConfig
	baseBranch       string
}

func NewProcessIssue(
	engine output.ResolutionEngine,
	jobQueue output.JobQueue,
	workspace output.WorkspaceManager,
	tracker output.IssueTracker,
	logger output.Logger,
	newTools func(root string) (output.ToolProvider, error),
	escalationConfig EscalationConfig,
	baseBranch string,
) *ProcessIssue {
	if escalationConfig.FailuresPerTier == 0 {
		escalationConfig.FailuresPerTier = 2 // default
	}
	if baseBranch == "" {
		baseBranch = "main"
	}
	return &ProcessIssue{
		engine:           engine,
		jobQueue:         jobQueue,
		workspace:        workspace,
		tracker:          tracker,
		logger:           logger,
		newTools:         newTools,
		escalationConfig: escalationConfig,
		baseBranch:       baseBranch,
	}
}

// SetInternalRepo enables reading issues from the internal tracker store
// instead of the remote tracker. When set, status transitions and comments
// are written to the internal store; remote tracker calls become best-effort.
func (uc *ProcessIssue) SetInternalRepo(repo output.InternalIssueRepository) {
	uc.internalRepo = repo
}

func (uc *ProcessIssue) Execute(ctx context.Context, j *job.Job) error {
	logger := uc.logger.WithJob(j.ID)

	logger.Info("processing issue", ports.F("issue_id", j.IssueID))

	iss, err := uc.fetchAndTransitionIssue(ctx, j, logger)
	if err != nil {
		return uc.handleFailure(ctx, j, fmt.Errorf("fetch issue: %w", err))
	}

	branchName := fmt.Sprintf("naoki/%s", j.IssueID)
	workspacePath, err := uc.workspace.CreateWorktree(ctx, j.IssueID, branchName, uc.baseBranch)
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

		prBody := fmt.Sprintf("Resolves %s", j.IssueID)
		prURL, prErr := uc.workspace.CreatePR(ctx, workspacePath, iss.Title, prBody, uc.baseBranch)
		if prErr != nil {
			return uc.handleFailure(ctx, j, fmt.Errorf("create PR: %w", prErr))
		}
		logger.Info("PR created", ports.F("url", prURL))

		// Best-effort: link PR back to the issue tracker
		if commentErr := uc.tracker.AddComment(ctx, j.IssueID, "PR created: "+prURL); commentErr != nil {
			logger.Error("failed to add PR comment to tracker", ports.F("error", commentErr.Error()))
		}

		if completeErr := j.Complete(); completeErr != nil {
			return fmt.Errorf("mark job completed: %w", completeErr)
		}

		uc.transitionIssueDone(ctx, j, logger)
	}

	return uc.jobQueue.Update(ctx, j)
}

func (uc *ProcessIssue) handleReturn(ctx context.Context, j *job.Job, err error) error {
	uc.logger.WithJob(j.ID).Info("issue returned", ports.F("reason", err.Error()))

	// Format structured return comment — best-effort to tracker
	comment := uc.formatReturnComment(j, err)
	if commentErr := uc.tracker.AddComment(ctx, j.IssueID, comment); commentErr != nil {
		uc.logger.WithJob(j.ID).Error("failed to add return comment", ports.F("error", commentErr.Error()))
	}

	// Also add comment to internal store if available
	uc.addInternalComment(ctx, j, comment)

	if returnErr := j.Return(err.Error()); returnErr != nil {
		return fmt.Errorf("mark job returned: %w (original: %v)", returnErr, err)
	}

	if updateErr := uc.jobQueue.Update(ctx, j); updateErr != nil {
		return fmt.Errorf("update returned job: %w", updateErr)
	}

	return nil
}

func (uc *ProcessIssue) formatReturnComment(j *job.Job, err error) string {
	var sb strings.Builder

	sb.WriteString("## Naoki Return Report\n\n")

	sb.WriteString(fmt.Sprintf("**Phase:** %s\n", j.Phase))
	sb.WriteString(fmt.Sprintf("**Complexity:** %s\n", j.ComplexityTier))
	if j.EscalationCount > 0 {
		sb.WriteString(fmt.Sprintf("**Escalation attempts:** %d\n", j.EscalationCount))
	}
	sb.WriteString("\n")

	if j.ReturnCtx != nil {
		if len(j.ReturnCtx.AttemptedSteps) > 0 {
			sb.WriteString("### What was attempted\n")
			for _, step := range j.ReturnCtx.AttemptedSteps {
				sb.WriteString(fmt.Sprintf("- %s\n", step))
			}
			sb.WriteString("\n")
		}

		if j.ReturnCtx.BlockingIssue != "" {
			sb.WriteString("### Blocking issue\n")
			sb.WriteString(j.ReturnCtx.BlockingIssue + "\n\n")
		}

		if len(j.ReturnCtx.Suggestions) > 0 {
			sb.WriteString("### Suggestions to unblock\n")
			for _, suggestion := range j.ReturnCtx.Suggestions {
				sb.WriteString(fmt.Sprintf("- %s\n", suggestion))
			}
			sb.WriteString("\n")
		}
	} else {
		sb.WriteString("### Issue\n")
		sb.WriteString(err.Error() + "\n")
	}

	return sb.String()
}

func (uc *ProcessIssue) handleFailure(ctx context.Context, j *job.Job, err error) error {
	logger := uc.logger.WithJob(j.ID)
	logger.Error("job failed", ports.F("error", err.Error()))

	j.IncrementFailure()

	if j.ShouldEscalate(uc.escalationConfig.FailuresPerTier) {
		if escalateErr := j.Escalate(); escalateErr == nil {
			j.ResetFailureCount()
			logger.Info("escalating job to higher complexity tier",
				ports.F("new_tier", string(j.ComplexityTier)),
				ports.F("escalation_count", j.EscalationCount),
			)

			if requeueErr := j.Requeue(); requeueErr != nil {
				j.Status = job.StatusPending
				j.Error = nil
				j.StartedAt = nil
				j.CompletedAt = nil
			}

			if updateErr := uc.jobQueue.Update(ctx, j); updateErr != nil {
				return fmt.Errorf("update escalated job: %w (original: %v)", updateErr, err)
			}

			return nil
		}
		logger.Info("job at maximum complexity tier, cannot escalate further")
	}

	if failErr := j.Fail(err.Error()); failErr != nil {
		return fmt.Errorf("mark job failed: %w (original: %v)", failErr, err)
	}

	// Always comment on the issue so the user knows what happened.
	comment := uc.formatDiagnosticComment(j, err)
	if commentErr := uc.tracker.AddComment(ctx, j.IssueID, comment); commentErr != nil {
		logger.Error("failed to add diagnostic comment", ports.F("error", commentErr.Error()))
	}
	uc.addInternalComment(ctx, j, comment)

	// Return issue to a processable status so it can be picked up again.
	uc.transitionIssueTodo(ctx, j, logger)

	if updateErr := uc.jobQueue.Update(ctx, j); updateErr != nil {
		return fmt.Errorf("update failed job: %w (original: %v)", updateErr, err)
	}

	return err
}

func (uc *ProcessIssue) formatDiagnosticComment(j *job.Job, err error) string {
	var sb strings.Builder

	sb.WriteString("## Naoki Diagnostic Report\n\n")
	sb.WriteString("This issue could not be resolved after exhausting all escalation attempts.\n\n")

	sb.WriteString(fmt.Sprintf("**Final Phase:** %s\n", j.Phase))
	sb.WriteString(fmt.Sprintf("**Complexity Tier:** %s (maximum)\n", j.ComplexityTier))
	sb.WriteString(fmt.Sprintf("**Escalation Attempts:** %d\n", j.EscalationCount))
	sb.WriteString(fmt.Sprintf("**Total Failures:** %d\n\n", j.FailureCount))

	sb.WriteString("### Final Error\n")
	sb.WriteString(err.Error() + "\n\n")

	sb.WriteString("### Recommendation\n")
	sb.WriteString("This issue may require human intervention. Consider:\n")
	sb.WriteString("- Breaking down the issue into smaller, more focused tasks\n")
	sb.WriteString("- Providing additional context or acceptance criteria\n")
	sb.WriteString("- Manual resolution with Naoki assisting on subtasks\n")

	return sb.String()
}

// ---------------------------------------------------------------------------
// Internal tracker helpers
// ---------------------------------------------------------------------------

// fetchAndTransitionIssue fetches the issue and transitions it to in_progress.
// When an internal repo is configured and the job has an InternalIssueID, it
// reads from the internal store and transitions there. Otherwise falls back
// to the remote tracker.
func (uc *ProcessIssue) fetchAndTransitionIssue(ctx context.Context, j *job.Job, logger output.Logger) (issue.Issue, error) {
	if uc.internalRepo != nil && j.InternalIssueID != "" {
		iss, err := uc.internalRepo.Get(ctx, j.InternalIssueID)
		if err != nil {
			return issue.Issue{}, err
		}

		// Transition to in_progress in the internal store.
		if !iss.Status.IsFinal() && iss.Status != issue.StatusInProgress {
			iss.Status = issue.StatusInProgress
			iss.UpdatedAt = timeNow()
			if updateErr := uc.internalRepo.Update(ctx, iss); updateErr != nil {
				logger.Error("failed to update internal issue status", ports.F("error", updateErr.Error()))
			}
		}

		// Best-effort: also update remote tracker status.
		if iss.ExternalID != "" {
			if err := uc.tracker.UpdateStatus(ctx, iss.ExternalID, issue.StatusInProgress); err != nil {
				logger.Error("failed to update remote issue status to in_progress", ports.F("error", err.Error()))
			}
		}

		return iss, nil
	}

	// Legacy path: read from remote tracker.
	if err := uc.tracker.UpdateStatus(ctx, j.IssueID, issue.StatusInProgress); err != nil {
		logger.Error("failed to update issue status to in_progress", ports.F("error", err.Error()))
	}
	return uc.tracker.GetIssue(ctx, j.IssueID)
}

// transitionIssueDone marks the issue as done in internal store (if available)
// and best-effort on the remote tracker.
func (uc *ProcessIssue) transitionIssueDone(ctx context.Context, j *job.Job, logger output.Logger) {
	externalID := j.IssueID // default: use job's issue ID for remote tracker

	if uc.internalRepo != nil && j.InternalIssueID != "" {
		iss, err := uc.internalRepo.Get(ctx, j.InternalIssueID)
		if err == nil {
			iss.Status = issue.StatusDone
			iss.UpdatedAt = timeNow()
			if updateErr := uc.internalRepo.Update(ctx, iss); updateErr != nil {
				logger.Error("failed to update internal issue to done", ports.F("error", updateErr.Error()))
			}
			if iss.ExternalID != "" {
				externalID = iss.ExternalID
			}
		}
	}

	// Best-effort: remote tracker.
	if statusErr := uc.tracker.UpdateStatus(ctx, externalID, issue.StatusDone); statusErr != nil {
		logger.Error("failed to update issue status to done", ports.F("error", statusErr.Error()))
	} else {
		logger.Info("issue status updated to done")
	}
}

// transitionIssueTodo resets issue to todo for retry.
func (uc *ProcessIssue) transitionIssueTodo(ctx context.Context, j *job.Job, logger output.Logger) {
	externalID := j.IssueID

	if uc.internalRepo != nil && j.InternalIssueID != "" {
		iss, err := uc.internalRepo.Get(ctx, j.InternalIssueID)
		if err == nil && !iss.Status.IsFinal() {
			iss.Status = issue.StatusTodo
			iss.UpdatedAt = timeNow()
			if updateErr := uc.internalRepo.Update(ctx, iss); updateErr != nil {
				logger.Error("failed to reset internal issue status", ports.F("error", updateErr.Error()))
			}
			if iss.ExternalID != "" {
				externalID = iss.ExternalID
			}
		}
	}

	if statusErr := uc.tracker.UpdateStatus(ctx, externalID, issue.StatusTodo); statusErr != nil {
		logger.Error("failed to reset issue status", ports.F("error", statusErr.Error()))
	}
}

// addInternalComment is a no-op when internal repo is not configured.
// Comments are stored on the issue for later outbound sync.
func (uc *ProcessIssue) addInternalComment(ctx context.Context, j *job.Job, comment string) {
	if uc.internalRepo == nil || j.InternalIssueID == "" {
		return
	}
	iss, err := uc.internalRepo.Get(ctx, j.InternalIssueID)
	if err != nil {
		return
	}
	iss.Comments = append(iss.Comments, issue.Comment{Body: comment, CreatedAt: timeNow()})
	iss.UpdatedAt = timeNow()
	_ = uc.internalRepo.Update(ctx, iss)
}
