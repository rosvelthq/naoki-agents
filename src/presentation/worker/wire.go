package main

import (
	"fmt"

	"naokiagents/core/application/services"
	"naokiagents/core/application/usecases"
	"naokiagents/core/application/workers"
	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"

	"naokiagents/adapters/llmclient/deepseek"
	"naokiagents/adapters/toolprovider/composite"
	"naokiagents/adapters/toolprovider/mcpbeta"
	"naokiagents/adapters/toolprovider/platform"
	gitworkspace "naokiagents/adapters/workspace/git"

	notiontracker "naokiagents/adapters/issuetracker/notion"
	sqliteadapter "naokiagents/adapters/jobqueue/sqlite"
	notioninfra "naokiagents/infrastructure/notion"
	sqliteinfra "naokiagents/infrastructure/sqlite"
)

// Wire instantiates all adapters, services, and workers from config.
func Wire(cfg Config, logger ports.Logger) (*App, error) {
	// 1. SQLite database
	db, err := sqliteinfra.Open(cfg.Queue.DBPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if err := sqliteinfra.Migrate(db.DB()); err != nil {
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	// 2. Job queue
	jobQueue := sqliteadapter.New(db.DB())

	// 3. LLM client
	llmClient := deepseek.New(deepseek.Config{
		APIKey:       cfg.LLM.APIKey,
		BaseURL:      cfg.LLM.BaseURL,
		DefaultModel: cfg.LLM.DefaultModel,
		Models:       cfg.LLM.Models,
		Timeout:      cfg.LLM.Timeout,
		MaxRetries:   cfg.LLM.MaxRetries,
	})

	// 4. Agent models (string map → ModelTier map)
	agentModels := make(map[agent.ModelTier]string, len(cfg.LLM.Models))
	for tier, model := range cfg.LLM.Models {
		agentModels[agent.ModelTier(tier)] = model
	}

	// 5. Notion client
	notionClient := notioninfra.NewClient(notioninfra.Config{
		Token: cfg.Tracker.NotionToken,
	})

	// 6. Issue tracker
	tracker := notiontracker.NewTracker(notionClient, notiontracker.Config{
		DatabaseID:           cfg.Tracker.DatabaseID,
		AssigneeProperty:     cfg.Tracker.AssigneeProperty,
		StatusProperty:       cfg.Tracker.StatusProperty,
		PriorityProperty:    cfg.Tracker.PriorityProperty,
		TitleProperty:       cfg.Tracker.TitleProperty,
		DescriptionProperty: cfg.Tracker.DescriptionProperty,
		DueDateProperty:     cfg.Tracker.DueDateProperty,
		ProcessableStatuses: cfg.Tracker.ProcessableStatuses,
		AgentAssigneeValue:  cfg.Tracker.AgentAssigneeValue,
		StatusMap:           parseStatusMap(cfg.Tracker.StatusMap),
		PriorityMap:         parsePriorityMap(cfg.Tracker.PriorityMap),
	})

	// 7. MCP tools (optional, shared across worktrees)
	var mcpProvider *mcpbeta.Provider

	if len(cfg.Tools.MCP) > 0 {
		serverConfigs := make(map[string]mcpbeta.ServerConfig, len(cfg.Tools.MCP))
		for name, sc := range cfg.Tools.MCP {
			if sc.Disabled {
				continue
			}
			serverConfigs[name] = mcpbeta.ServerConfig{
				Command: sc.Command,
				Args:    sc.Args,
				Env:     sc.Env,
			}
		}
		if len(serverConfigs) > 0 {
			mcpProvider = mcpbeta.New(serverConfigs)
		}
	}

	// 8. Tool factory: creates workspace-scoped tool providers per worktree
	newTools := func(root string) (ports.ToolProvider, error) {
		pp := platform.New(root, platform.OSCommandRunner{})
		if err := platform.RegisterAllTools(pp); err != nil {
			return nil, fmt.Errorf("register platform tools: %w", err)
		}
		if mcpProvider != nil {
			return composite.New(pp, mcpProvider), nil
		}
		return composite.New(pp), nil
	}

	// 9. Workspace manager
	workspace := gitworkspace.New(cfg.Workspace.RepoPath, cfg.Workspace.WorktreeDir, gitworkspace.OSCommandRunner{})

	// 10. Pipeline
	pipeline := services.NewPipeline(
		llmClient,
		workspace,
		jobQueue,
		logger,
		services.DefaultPhaseConfigs(),
		agentModels,
		cfg.Agent.MaxRetries,
	)

	// 11. Use cases
	processIssue := usecases.NewProcessIssue(pipeline, jobQueue, workspace, tracker, logger, newTools)
	syncIssues := usecases.NewSyncIssues(tracker, jobQueue, logger)

	// 12. Workers
	issueWorker := workers.NewIssueWorker(jobQueue, processIssue, logger, cfg.Agent.Concurrency)
	syncWorker := workers.NewSyncWorker(syncIssues, cfg.Agent.ID, cfg.Agent.SyncInterval, logger)

	return &App{
		issueWorker: issueWorker,
		syncWorker:  syncWorker,
		db:          db,
		mcpProvider: mcpProvider,
		logger:      logger,
	}, nil
}

func parseStatusMap(m map[string]string) map[string]issue.Status {
	result := make(map[string]issue.Status, len(m))
	for k, v := range m {
		result[k] = issue.Status(v)
	}
	return result
}

func parsePriorityMap(m map[string]string) map[string]issue.Priority {
	result := make(map[string]issue.Priority, len(m))
	for k, v := range m {
		result[k] = issue.ParsePriority(v)
	}
	return result
}
