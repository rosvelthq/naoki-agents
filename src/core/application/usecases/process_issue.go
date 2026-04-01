package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/project"
	"naokiagents/core/ports"
)

type EscalationConfig struct {
	FailuresPerTier int
}

// RepoWorktree describes a repository worktree for multi-repo tool creation.
type RepoWorktree struct {
	Path  string // worktree filesystem path
	Label string // human-readable label (e.g., "repo-name (remote-url)")
}

type ProcessIssue struct {
	engine           ports.ResolutionEngine
	jobQueue         ports.JobQueue
	workspace        ports.WorkspaceManager
	tracker          ports.IssueTracker
	logger           ports.Logger
	newTools         func(root string) (ports.ToolProvider, error)
	escalationConfig EscalationConfig
	baseBranch       string
}

func NewProcessIssue(
	engine ports.ResolutionEngine,
	jobQueue ports.JobQueue,
	workspace ports.WorkspaceManager,
	tracker ports.IssueTracker,
	logger ports.Logger,
	newTools func(root string) (ports.ToolProvider, error),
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

		if statusErr := uc.tracker.UpdateStatus(ctx, j.IssueID, issue.StatusDone); statusErr != nil {
			logger.Error("failed to update issue status to done", ports.F("error", statusErr.Error()))
		} else {
			logger.Info("issue status updated to done")
		}
	}

	return uc.jobQueue.Update(ctx, j)
}

func (uc *ProcessIssue) handleReturn(ctx context.Context, j *job.Job, err error) error {
	uc.logger.WithJob(j.ID).Info("issue returned", ports.F("reason", err.Error()))

	// Format structured return comment
	comment := uc.formatReturnComment(j, err)
	if commentErr := uc.tracker.AddComment(ctx, j.IssueID, comment); commentErr != nil {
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

	// Return issue to a processable status so it can be picked up again.
	if statusErr := uc.tracker.UpdateStatus(ctx, j.IssueID, issue.StatusTodo); statusErr != nil {
		logger.Error("failed to reset issue status", ports.F("error", statusErr.Error()))
	}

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

// ProcessIssueMultiProject handles issue processing with multi-project support.
// It supports dynamic repository selection when a project has multiple repos.
type ProcessIssueMultiProject struct {
	engine            ports.ResolutionEngine
	jobQueue          ports.JobQueue
	workspaces        map[string]ports.WorkspaceManager // repoID → workspace
	projectRepos      map[string][]project.Repository   // projectID → repos
	trackers          map[string]ports.IssueTracker     // compositeKey → tracker
	registry          ports.ProjectRegistry
	issueStore        ports.IssueStore
	llm               ports.LLMClient
	logger            ports.Logger
	newTools          func(root string) (ports.ToolProvider, error)
	newMultiRepoTools func(repos map[string]RepoWorktree) (ports.ToolProvider, error)
	escalationConfig  EscalationConfig
}

func NewProcessIssueMultiProject(
	engine ports.ResolutionEngine,
	jobQueue ports.JobQueue,
	workspaces map[string]ports.WorkspaceManager,
	projectRepos map[string][]project.Repository,
	trackers map[string]ports.IssueTracker,
	registry ports.ProjectRegistry,
	issueStore ports.IssueStore,
	llm ports.LLMClient,
	logger ports.Logger,
	newTools func(root string) (ports.ToolProvider, error),
	newMultiRepoTools func(repos map[string]RepoWorktree) (ports.ToolProvider, error),
	escalationConfig EscalationConfig,
) *ProcessIssueMultiProject {
	if escalationConfig.FailuresPerTier == 0 {
		escalationConfig.FailuresPerTier = 2
	}
	return &ProcessIssueMultiProject{
		engine:            engine,
		jobQueue:          jobQueue,
		workspaces:        workspaces,
		projectRepos:      projectRepos,
		trackers:          trackers,
		registry:          registry,
		issueStore:        issueStore,
		llm:               llm,
		logger:            logger,
		newTools:          newTools,
		newMultiRepoTools: newMultiRepoTools,
		escalationConfig:  escalationConfig,
	}
}

func (uc *ProcessIssueMultiProject) Execute(ctx context.Context, j *job.Job) error {
	logger := uc.logger.WithJob(j.ID)

	logger.Info("processing issue",
		ports.F("issue_id", j.IssueID),
		ports.F("project_id", j.ProjectID),
	)

	// Get project
	proj, err := uc.registry.Get(ctx, j.ProjectID)
	if err != nil {
		return uc.handleFailure(ctx, j, nil, fmt.Errorf("get project %s: %w", j.ProjectID, err))
	}
	if proj == nil {
		return uc.handleFailure(ctx, j, nil, fmt.Errorf("unknown project %s", j.ProjectID))
	}

	// Resolve tracker for this issue
	tracker := uc.resolveTracker(ctx, proj, j.IssueID)
	if tracker == nil {
		return uc.handleFailure(ctx, j, nil, fmt.Errorf("no tracker found for project %s", j.ProjectID))
	}

	if err := tracker.UpdateStatus(ctx, j.IssueID, issue.StatusInProgress); err != nil {
		logger.Error("failed to update issue status to in_progress", ports.F("error", err.Error()))
	}

	iss, err := tracker.GetIssue(ctx, j.IssueID)
	if err != nil {
		return uc.handleFailure(ctx, j, tracker, fmt.Errorf("fetch issue: %w", err))
	}

	// Select repositories for this issue
	repos := uc.projectRepos[j.ProjectID]
	if len(repos) == 0 {
		return uc.handleFailure(ctx, j, tracker, fmt.Errorf("no repositories for project %s", j.ProjectID))
	}

	selectedRepos, strategy, err := uc.selectRepositories(ctx, &iss, repos, j)
	if err != nil {
		return uc.handleFailure(ctx, j, tracker, fmt.Errorf("select repositories: %w", err))
	}

	logger.Info("repositories selected",
		ports.F("count", len(selectedRepos)),
		ports.F("strategy", strategy),
	)

	// Split strategy: decompose into sub-jobs per repository
	if strategy == strategySplit && len(selectedRepos) > 1 {
		return uc.executeWithSubJobs(ctx, j, &iss, proj, selectedRepos, tracker)
	}

	// Create worktrees for selected repos
	var worktrees []worktreeInfo

	for _, repo := range selectedRepos {
		ws, ok := uc.workspaces[repo.ID]
		if !ok {
			return uc.handleFailure(ctx, j, tracker, fmt.Errorf("no workspace for repo %s", repo.ID))
		}
		branchName := fmt.Sprintf("naoki/%s/%s", j.ProjectID, j.IssueID)
		wtPath, wtErr := ws.CreateWorktree(ctx, j.IssueID, branchName, proj.BaseBranch)
		if wtErr != nil {
			// Clean up already-created worktrees
			for _, wt := range worktrees {
				_ = wt.workspace.CleanupWorktree(ctx, j.IssueID)
			}
			return uc.handleFailure(ctx, j, tracker, fmt.Errorf("create worktree for repo %s: %w", repo.ID, wtErr))
		}
		worktrees = append(worktrees, worktreeInfo{repoID: repo.ID, workspace: ws, path: wtPath})
	}
	defer func() {
		for _, wt := range worktrees {
			if cleanErr := wt.workspace.CleanupWorktree(ctx, j.IssueID); cleanErr != nil {
				logger.Error("failed to cleanup worktree", ports.F("repo_id", wt.repoID), ports.F("error", cleanErr.Error()))
			}
		}
	}()

	// Create tools — single-repo or multi-repo provider
	tools, err := uc.createTools(worktrees, selectedRepos)
	if err != nil {
		return uc.handleFailure(ctx, j, tracker, fmt.Errorf("create tools: %w", err))
	}

	issCtx := issue.IssueContext{
		Objective: iss.Title,
		Context:   iss.Description,
		RawIssue:  &iss,
	}

	// Fetch project directives — non-fatal on error.
	directives, dirErr := uc.registry.ListDirectives(ctx, j.ProjectID)
	if dirErr != nil {
		logger.Warn("failed to fetch directives; proceeding without them", ports.F("error", dirErr.Error()))
	} else {
		issCtx.Directives = directives
	}

	result, err := uc.engine.Run(ctx, j, issCtx, tools)
	if err != nil {
		if errors.Is(err, ports.ErrIssueReturned) {
			return uc.handleReturn(ctx, j, tracker, err)
		}
		return uc.handleFailure(ctx, j, tracker, fmt.Errorf("pipeline: %w", err))
	}

	if result.Status == job.StatusCompleted {
		// Commit and create PR for each repo that has changes
		var prURLs []string
		for _, wt := range worktrees {
			if commitErr := wt.workspace.CommitChanges(ctx, wt.path, fmt.Sprintf("fix: %s", iss.Title)); commitErr != nil {
				logger.Info("no changes to commit in repo", ports.F("repo_id", wt.repoID))
				continue
			}

			prBody := fmt.Sprintf("Resolves %s", j.IssueID)
			if iss.SourceURL != "" {
				prBody = fmt.Sprintf("Resolves [%s](%s)", j.IssueID, iss.SourceURL)
			}
			prURL, prErr := wt.workspace.CreatePR(ctx, wt.path, iss.Title, prBody, proj.BaseBranch)
			if prErr != nil {
				logger.Error("failed to create PR", ports.F("repo_id", wt.repoID), ports.F("error", prErr.Error()))
				continue
			}
			prURLs = append(prURLs, prURL)
			logger.Info("PR created", ports.F("repo_id", wt.repoID), ports.F("url", prURL))
		}

		// Link PRs back to the issue tracker
		if len(prURLs) > 0 {
			comment := "PRs created:\n"
			for _, url := range prURLs {
				comment += "- " + url + "\n"
			}
			if commentErr := tracker.AddComment(ctx, j.IssueID, comment); commentErr != nil {
				logger.Error("failed to add PR comment to tracker", ports.F("error", commentErr.Error()))
			}
		}

		if completeErr := j.Complete(); completeErr != nil {
			return fmt.Errorf("mark job completed: %w", completeErr)
		}

		if statusErr := tracker.UpdateStatus(ctx, j.IssueID, issue.StatusDone); statusErr != nil {
			logger.Error("failed to update issue status to done", ports.F("error", statusErr.Error()))
		} else {
			logger.Info("issue status updated to done")
		}
	}

	return uc.jobQueue.Update(ctx, j)
}

// worktreeInfo pairs a repository with its created worktree path.
type worktreeInfo struct {
	repoID    string
	workspace ports.WorkspaceManager
	path      string
}

// createTools builds a ToolProvider for the selected worktrees.
// Single-repo uses the standard tool factory; multi-repo uses the
// MultiRepoToolProvider with switch_repository/list_repositories tools.
func (uc *ProcessIssueMultiProject) createTools(worktrees []worktreeInfo, repos []project.Repository) (ports.ToolProvider, error) {
	if len(worktrees) == 1 {
		return uc.newTools(worktrees[0].path)
	}

	// Build label map for multi-repo
	repoLabels := make(map[string]string, len(repos))
	for _, r := range repos {
		repoLabels[r.ID] = fmt.Sprintf("%s (%s)", filepath.Base(r.LocalPath), r.Remote)
	}

	repoWorktrees := make(map[string]RepoWorktree, len(worktrees))
	for _, wt := range worktrees {
		repoWorktrees[wt.repoID] = RepoWorktree{
			Path:  wt.path,
			Label: repoLabels[wt.repoID],
		}
	}

	if uc.newMultiRepoTools != nil {
		return uc.newMultiRepoTools(repoWorktrees)
	}
	// Fallback if multi-repo factory not set
	return uc.newTools(worktrees[0].path)
}

// repoSelectionStrategy indicates how the agent should handle multi-repo work.
const (
	strategySwitch = "switch" // Agent works across repos in one job
	strategySplit  = "split"  // Decompose into sub-jobs per repo
)

// selectRepositories determines which repositories an issue should target.
// For single-repo projects, it returns that repo immediately. For multi-repo
// projects, it uses the LLM to analyze the issue and pick the right repo(s).
func (uc *ProcessIssueMultiProject) selectRepositories(
	ctx context.Context,
	iss *issue.Issue,
	repos []project.Repository,
	j *job.Job,
) ([]project.Repository, string, error) {
	// Single repo — no selection needed
	if len(repos) <= 1 {
		return repos, strategySwitch, nil
	}

	// Use cached selection on resume
	if len(j.RepositoryIDs) > 0 {
		var selected []project.Repository
		for _, rid := range j.RepositoryIDs {
			for _, r := range repos {
				if r.ID == rid {
					selected = append(selected, r)
				}
			}
		}
		if len(selected) > 0 {
			strategy := strategySwitch
			if len(selected) > 1 {
				strategy = strategySplit
			}
			return selected, strategy, nil
		}
	}

	// LLM-based selection
	selected, strategy, err := uc.selectReposWithLLM(ctx, iss, repos)
	if err != nil {
		uc.logger.Warn("LLM repo selection failed, using primary",
			ports.F("error", err.Error()),
		)
		return repos[:1], strategySwitch, nil
	}

	// Cache selection on job
	ids := make([]string, len(selected))
	for i, r := range selected {
		ids[i] = r.ID
	}
	j.RepositoryIDs = ids

	return selected, strategy, nil
}

// selectReposWithLLM asks the LLM which repositories are relevant to an issue.
func (uc *ProcessIssueMultiProject) selectReposWithLLM(
	ctx context.Context,
	iss *issue.Issue,
	repos []project.Repository,
) ([]project.Repository, string, error) {
	// Build repo list for prompt
	var repoList strings.Builder
	for i, r := range repos {
		fmt.Fprintf(&repoList, "%d. id=%q remote=%q\n", i+1, r.ID, r.Remote)
	}

	prompt := fmt.Sprintf(
		"You are a repository router. Given an issue and available repositories, "+
			"determine which repository(ies) this issue should be worked on.\n\n"+
			"Repositories:\n%s\n"+
			"Issue title: %s\n"+
			"Issue description:\n%s\n\n"+
			"Respond with a JSON object:\n"+
			"- \"repository_ids\": list of repository IDs that need changes\n"+
			"- \"strategy\": \"switch\" if the agent can handle all repos in one session, "+
			"or \"split\" if the work should be decomposed into independent sub-tasks per repo\n"+
			"- \"reasoning\": one-sentence explanation\n\n"+
			"CRITICAL: Raw JSON only. No markdown fences. Start with { and end with }.",
		repoList.String(), iss.Title, iss.Description,
	)

	resp, err := uc.llm.SendMessage(ctx, []ports.LLMMessage{
		{Role: ports.RoleUser, Content: prompt},
	}, nil, ports.LLMOptions{})
	if err != nil {
		return nil, "", fmt.Errorf("LLM call: %w", err)
	}

	var parsed struct {
		RepositoryIDs []string `json:"repository_ids"`
		Strategy      string   `json:"strategy"`
	}
	if err := json.Unmarshal([]byte(resp.Content), &parsed); err != nil {
		return nil, "", fmt.Errorf("parse LLM response: %w", err)
	}

	if len(parsed.RepositoryIDs) == 0 {
		return nil, "", fmt.Errorf("LLM returned no repository IDs")
	}

	// Map IDs back to repositories
	repoByID := make(map[string]project.Repository, len(repos))
	for _, r := range repos {
		repoByID[r.ID] = r
	}

	var selected []project.Repository
	for _, id := range parsed.RepositoryIDs {
		if r, ok := repoByID[id]; ok {
			selected = append(selected, r)
		}
	}

	if len(selected) == 0 {
		return nil, "", fmt.Errorf("LLM returned unrecognized repository IDs: %v", parsed.RepositoryIDs)
	}

	strategy := parsed.Strategy
	if strategy != strategySwitch && strategy != strategySplit {
		strategy = strategySwitch
	}

	return selected, strategy, nil
}

// executeWithSubJobs decomposes a multi-repo issue into independent child jobs,
// one per repository. The parent job transitions to "waiting" and will be
// re-processed once all children complete.
func (uc *ProcessIssueMultiProject) executeWithSubJobs(
	ctx context.Context,
	j *job.Job,
	iss *issue.Issue,
	proj *project.Project,
	repos []project.Repository,
	tracker ports.IssueTracker,
) error {
	logger := uc.logger.WithJob(j.ID)

	// Check if sub-jobs already exist (resume case)
	existingSubJobs, err := uc.jobQueue.ListSubJobs(ctx, j.ID)
	if err != nil {
		return uc.handleFailure(ctx, j, tracker, fmt.Errorf("list sub-jobs: %w", err))
	}

	if len(existingSubJobs) > 0 {
		return uc.coordinateSubJobs(ctx, j, existingSubJobs, iss, proj, tracker)
	}

	// Create sub-jobs — one per repository
	for _, repo := range repos {
		id, err := generateID()
		if err != nil {
			return uc.handleFailure(ctx, j, tracker, fmt.Errorf("generate sub-job ID: %w", err))
		}
		subJob := job.NewSubJob(id, j.IssueID, j.ProjectID, j.ID, repo.ID, j.Priority)
		if err := uc.jobQueue.Enqueue(ctx, subJob); err != nil {
			return uc.handleFailure(ctx, j, tracker, fmt.Errorf("enqueue sub-job for repo %s: %w", repo.ID, err))
		}
		logger.Info("created sub-job",
			ports.F("sub_job_id", id),
			ports.F("repo_id", repo.ID),
			ports.F("repo_remote", repo.Remote),
		)
	}

	// Comment on the issue about the decomposition
	comment := fmt.Sprintf("Decomposed into %d repository-specific sub-tasks.", len(repos))
	if commentErr := tracker.AddComment(ctx, j.IssueID, comment); commentErr != nil {
		logger.Error("failed to add decomposition comment", ports.F("error", commentErr.Error()))
	}

	// Mark parent as completed — sub-jobs will handle the rest independently
	if completeErr := j.Complete(); completeErr != nil {
		return fmt.Errorf("mark parent job completed: %w", completeErr)
	}
	return uc.jobQueue.Update(ctx, j)
}

// coordinateSubJobs checks the status of all child jobs and aggregates results.
func (uc *ProcessIssueMultiProject) coordinateSubJobs(
	ctx context.Context,
	j *job.Job,
	subJobs []*job.Job,
	iss *issue.Issue,
	proj *project.Project,
	tracker ports.IssueTracker,
) error {
	logger := uc.logger.WithJob(j.ID)

	var completed, failed, pending int
	for _, sj := range subJobs {
		switch sj.Status {
		case job.StatusCompleted:
			completed++
		case job.StatusFailed, job.StatusReturned:
			failed++
		default:
			pending++
		}
	}

	logger.Info("sub-job status",
		ports.F("completed", completed),
		ports.F("failed", failed),
		ports.F("pending", pending),
	)

	if pending > 0 {
		// Sub-jobs still running — parent will be re-processed later
		return nil
	}

	if failed > 0 {
		return uc.handleFailure(ctx, j, tracker,
			fmt.Errorf("%d of %d sub-jobs failed", failed, len(subJobs)))
	}

	// All completed
	if completeErr := j.Complete(); completeErr != nil {
		return fmt.Errorf("mark parent completed: %w", completeErr)
	}

	if statusErr := tracker.UpdateStatus(ctx, j.IssueID, issue.StatusDone); statusErr != nil {
		logger.Error("failed to update issue status to done", ports.F("error", statusErr.Error()))
	}

	return uc.jobQueue.Update(ctx, j)
}

// resolveTracker finds the correct tracker for an issue by looking up which
// tracker the issue was synced from. Falls back to the first project tracker
// if the issue store lookup fails.
func (uc *ProcessIssueMultiProject) resolveTracker(ctx context.Context, p *project.Project, issueID string) ports.IssueTracker {
	if len(p.IssueTrackers) == 0 {
		return nil
	}

	// Look up the issue to find its tracker
	if uc.issueStore != nil {
		iss, err := uc.issueStore.GetByID(ctx, issueID)
		if err == nil && iss != nil && iss.IssTrackerID != "" {
			for _, ref := range p.IssueTrackers {
				if ref.ID == iss.IssTrackerID {
					compositeKey := fmt.Sprintf("%s:%s", ref.Type, ref.DashboardID)
					if tracker, ok := uc.trackers[compositeKey]; ok {
						return tracker
					}
				}
			}
		}
	}

	// Fallback: first tracker
	trackerRef := p.IssueTrackers[0]
	trackerID := fmt.Sprintf("%s:%s", trackerRef.Type, trackerRef.DashboardID)
	return uc.trackers[trackerID]
}

func (uc *ProcessIssueMultiProject) handleReturn(ctx context.Context, j *job.Job, tracker ports.IssueTracker, err error) error {
	uc.logger.WithJob(j.ID).Info("issue returned", ports.F("reason", err.Error()))

	comment := formatReturnComment(j, err)
	if tracker != nil {
		if commentErr := tracker.AddComment(ctx, j.IssueID, comment); commentErr != nil {
			uc.logger.WithJob(j.ID).Error("failed to add return comment", ports.F("error", commentErr.Error()))
		}
	}

	if returnErr := j.Return(err.Error()); returnErr != nil {
		return fmt.Errorf("mark job returned: %w (original: %v)", returnErr, err)
	}

	if updateErr := uc.jobQueue.Update(ctx, j); updateErr != nil {
		return fmt.Errorf("update returned job: %w", updateErr)
	}

	return nil
}

func (uc *ProcessIssueMultiProject) handleFailure(ctx context.Context, j *job.Job, tracker ports.IssueTracker, err error) error {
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
	if tracker != nil {
		comment := formatDiagnosticComment(j, err)
		if commentErr := tracker.AddComment(ctx, j.IssueID, comment); commentErr != nil {
			logger.Error("failed to add diagnostic comment", ports.F("error", commentErr.Error()))
		}

		// Return issue to a processable status so it can be picked up again.
		if statusErr := tracker.UpdateStatus(ctx, j.IssueID, issue.StatusTodo); statusErr != nil {
			logger.Error("failed to reset issue status", ports.F("error", statusErr.Error()))
		}
	}

	if updateErr := uc.jobQueue.Update(ctx, j); updateErr != nil {
		return fmt.Errorf("update failed job: %w (original: %v)", updateErr, err)
	}

	return err
}

// Helper functions shared between single and multi-project implementations
func formatReturnComment(j *job.Job, err error) string {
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

func formatDiagnosticComment(j *job.Job, err error) string {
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
