package usecases

import (
	"naokiagents/core/application/usecases/jobs/process"
	"naokiagents/core/application/usecases/jobs/processmulti"
	"naokiagents/core/domain/project"
	"naokiagents/core/ports/output"
)

type EscalationConfig = process.EscalationConfig
type RepoWorktree = processmulti.RepoWorktree

type ProcessIssue = process.ProcessIssue
type ProcessIssueMultiProject = processmulti.ProcessIssueMultiProject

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
	return process.NewProcessIssue(engine, jobQueue, workspace, tracker, logger, newTools, escalationConfig, baseBranch)
}

func NewProcessIssueMultiProject(
	engine output.ResolutionEngine,
	jobQueue output.JobQueue,
	workspaces map[string]output.WorkspaceManager,
	projectRepos map[string][]project.Repository,
	trackers map[string]output.IssueTracker,
	registry output.ProjectRegistry,
	issueStore output.IssueStore,
	llm output.LLMClient,
	logger output.Logger,
	newTools func(root string) (output.ToolProvider, error),
	newMultiRepoTools func(repos map[string]RepoWorktree) (output.ToolProvider, error),
	escalationConfig EscalationConfig,
) *ProcessIssueMultiProject {
	return processmulti.NewProcessIssueMultiProject(
		engine,
		jobQueue,
		workspaces,
		projectRepos,
		trackers,
		registry,
		issueStore,
		llm,
		logger,
		newTools,
		newMultiRepoTools,
		processmulti.EscalationConfig{FailuresPerTier: escalationConfig.FailuresPerTier},
	)
}
