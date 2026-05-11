package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"naokiagents/core/application/usecases"
	"naokiagents/core/application/workers"
	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/project"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"

	staticauth "naokiagents/adapters/auth/static"
	"naokiagents/adapters/contextmanager"
	sqliteissuestore "naokiagents/adapters/issuestore/sqlite"
	sqlitebuiltinissue "naokiagents/adapters/issuetracker/builtin/sqlite"
	notiontracker "naokiagents/adapters/issuetracker/notion"
	sqlitejobqueue "naokiagents/adapters/jobqueue/sqlite"
	"naokiagents/adapters/llmclient/anthropic"
	"naokiagents/adapters/llmclient/deepseek"
	"naokiagents/adapters/llmclient/openai"
	sqliteregistry "naokiagents/adapters/projectregistry/sqlite"
	hatsu1 "naokiagents/adapters/resolutionengine/hatsu1"
	hatsu2 "naokiagents/adapters/resolutionengine/hatsu2"
	muttsu1 "naokiagents/adapters/resolutionengine/muttsu1"
	sqliteschemastore "naokiagents/adapters/schemastore/sqlite"
	"naokiagents/adapters/toolprovider/brave"
	"naokiagents/adapters/toolprovider/composite"
	"naokiagents/adapters/toolprovider/duckduckgo"
	"naokiagents/adapters/toolprovider/mcpbeta"
	"naokiagents/adapters/toolprovider/multirepo"
	"naokiagents/adapters/toolprovider/platform"
	gitworkspace "naokiagents/adapters/workspace/git"
	"naokiagents/core/domain/tracker"
	notioninfra "naokiagents/infrastructure/notion"
	sqliteinfra "naokiagents/infrastructure/sqlite"
)

// Hardwired defaults — no YAML config.
const (
	defaultConcurrency  = 5
	defaultSyncInterval = 5 * time.Minute
	defaultLLMTimeout   = 5 * time.Minute
	defaultMaxRetries   = 3
	defaultAgentID      = "naoki-1"
)

// WireProject sets up only what project CRUD commands need.
func WireProject(env Env) (accountID string, account *ports.Account, sqlDB *sql.DB, registry output.ProjectRegistry, schemaStore output.SchemaStore, llm output.LLMClient, cleanup func(), err error) {
	if err := os.MkdirAll(env.NaokiPath, 0o755); err != nil {
		return "", nil, nil, nil, nil, nil, nil, fmt.Errorf("create naoki path: %w", err)
	}

	db, err := sqliteinfra.Open(env.DBPath)
	if err != nil {
		return "", nil, nil, nil, nil, nil, nil, fmt.Errorf("open database: %w", err)
	}

	if err := sqliteinfra.Migrate(db.DB()); err != nil {
		db.Close()
		return "", nil, nil, nil, nil, nil, nil, fmt.Errorf("run migrations: %w", err)
	}

	acct, err := seedAccount(db)
	if err != nil {
		db.Close()
		return "", nil, nil, nil, nil, nil, nil, fmt.Errorf("seed account: %w", err)
	}

	reg := sqliteregistry.New(db.DB())
	ss := sqliteschemastore.New(db.DB())

	// LLM is optional for project commands — schema discovery degrades gracefully
	llmClient, _ := newLLMClient(env)

	return acct.ID, acct, db.DB(), reg, ss, llmClient, func() { db.Close() }, nil
}

// WireStart sets up the full worker with all adapters.
func WireStart(env Env, logger output.Logger) (*App, error) {
	if env.DeepSeekAPIKey == "" && env.AnthropicAPIKey == "" && env.OpenAIAPIKey == "" {
		return nil, fmt.Errorf("an LLM API key is required (set NAOKI_ENVS__DEEPSEEK_API_KEY, NAOKI_ENVS__ANTHROPIC_API_KEY, or NAOKI_ENVS__OPENAI_API_KEY)")
	}

	if err := os.MkdirAll(env.NaokiPath, 0o755); err != nil {
		return nil, fmt.Errorf("create naoki path: %w", err)
	}

	// 1. Database
	db, err := sqliteinfra.Open(env.DBPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := sqliteinfra.Migrate(db.DB()); err != nil {
		db.Close()
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	// 2. Seed default account
	acct, err := seedAccount(db)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("seed account: %w", err)
	}

	// 3. Job queue
	jobQueue := sqlitejobqueue.New(db.DB())

	// 4. LLM client (provider selected by env)
	llmClient, llmModels := newLLMClient(env)
	if llmClient == nil {
		db.Close()
		return nil, fmt.Errorf("failed to create LLM client — check API key configuration")
	}

	// 5. Agent model tiers
	agentModels := map[agent.ModelTier]string{
		agent.TierLight:  llmModels["light"],
		agent.TierMedium: llmModels["medium"],
		agent.TierHeavy:  llmModels["heavy"],
	}

	// 6. MCP tools (optional)
	var mcpProvider *mcpbeta.Provider
	// MCP servers can be added here in the future

	// 7. Search provider: DDG (free) by default, Brave (paid) when key is set.
	var searchProvider output.ToolProvider
	if env.BraveSearchAPIKey != "" {
		searchProvider = brave.New(env.BraveSearchAPIKey)
	} else {
		searchProvider = duckduckgo.New()
	}

	// 8. Tool factories
	newTools := func(root string) (output.ToolProvider, error) {
		pp := platform.New(root, platform.OSCommandRunner{})
		if err := platform.RegisterAllTools(pp); err != nil {
			return nil, fmt.Errorf("register platform tools: %w", err)
		}
		if err := platform.RegisterWebTools(pp); err != nil {
			return nil, fmt.Errorf("register web tools: %w", err)
		}
		providers := []output.ToolProvider{pp, searchProvider}
		if mcpProvider != nil {
			providers = append(providers, mcpProvider)
		}
		return composite.New(providers...), nil
	}

	// Multi-repo tool factory: creates a provider that wraps per-repo tool providers
	// with switch_repository / list_repositories virtual tools.
	newMultiRepoTools := func(repoWorktrees map[string]usecases.RepoWorktree) (output.ToolProvider, error) {
		entries := make(map[string]multirepo.RepoEntry, len(repoWorktrees))
		var firstID string
		for repoID, rw := range repoWorktrees {
			if firstID == "" {
				firstID = repoID
			}
			pp := platform.New(rw.Path, platform.OSCommandRunner{})
			if err := platform.RegisterAllTools(pp); err != nil {
				return nil, fmt.Errorf("register tools for repo %s: %w", repoID, err)
			}
			if err := platform.RegisterWebTools(pp); err != nil {
				return nil, fmt.Errorf("register web tools for repo %s: %w", repoID, err)
			}
			providers := []output.ToolProvider{pp, searchProvider}
			if mcpProvider != nil {
				providers = append(providers, mcpProvider)
			}
			provider := composite.New(providers...)
			entries[repoID] = multirepo.RepoEntry{
				Provider: provider,
				Label:    rw.Label,
				Path:     rw.Path,
			}
		}
		return multirepo.New(entries, firstID), nil
	}

	// 8. Project registry + schema store + issue store
	registry := sqliteregistry.New(db.DB())
	schemaStore := sqliteschemastore.New(db.DB())
	issueStore := sqliteissuestore.New(db.DB())

	// 9. Load projects and wire trackers
	ctx := context.Background()
	projects, err := registry.List(ctx)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("list projects: %w", err)
	}

	if len(projects) == 0 {
		logger.Warn("no projects registered — create one via the UI or 'naoki project create'")
	}

	// Resolve worktree base directory from config
	worktreeBase := env.DefaultWorktreeDir
	if worktreeBase != "" {
		worktreeBase = env.ResolveTemplatePath(worktreeBase, acct.Email)
	}

	trackers := make(map[string]output.IssueTracker)
	trackerInternalIDs := make(map[string]string)          // compositeKey → isstrackers.id
	workspaces := make(map[string]output.WorkspaceManager) // repoID → workspace
	projectRepos := make(map[string][]project.Repository)  // projectID → repos

	for _, p := range projects {
		if len(p.Repositories) == 0 {
			logger.Warn("project has no repositories, skipping", ports.F("project", p.Name))
			continue
		}
		projectRepos[p.ID] = p.Repositories
		for _, repo := range p.Repositories {
			repoName := filepath.Base(repo.LocalPath)
			worktreeDir := filepath.Join(worktreeBase, repoName)
			if worktreeBase == "" {
				worktreeDir = repo.LocalPath + "-worktrees"
			}
			workspaces[repo.ID] = gitworkspace.New(repo.LocalPath, worktreeDir, gitworkspace.OSCommandRunner{})
		}

		// Trackers
		for _, t := range p.IssueTrackers {
			if !t.Enabled {
				logger.Info("skipping disabled tracker", ports.F("tracker", fmt.Sprintf("%s:%s", t.Type, t.DashboardID)))
				continue
			}

			trackerID := fmt.Sprintf("%s:%s", t.Type, t.DashboardID)
			if _, exists := trackers[trackerID]; exists {
				continue
			}

			// Load stored field mappings to build dynamic config
			mappings, err := schemaStore.GetFieldMappings(ctx, t.ID)
			if err != nil {
				logger.Warn("failed to load field mappings, using defaults", ports.F("tracker", trackerID), ports.F("error", err.Error()))
			}

			tr, err := createTracker(t, env, logger, mappings)
			if err != nil {
				logger.Error("failed to create tracker", ports.F("tracker", trackerID), ports.F("error", err.Error()))
				continue
			}
			trackers[trackerID] = tr
			trackerInternalIDs[trackerID] = t.ID
		}
	}

	if len(trackers) == 0 {
		logger.Warn("no enabled trackers — internal issues only mode")
	}

	// 10. Resolution engine (uses primary workspace/tracker)
	var primaryWorkspace output.WorkspaceManager
	var primaryTracker output.IssueTracker
	for _, p := range projects {
		if repo, ok := p.PrimaryRepository(); ok {
			if ws, found := workspaces[repo.ID]; found {
				primaryWorkspace = ws
				break
			}
		}
	}
	for _, t := range trackers {
		primaryTracker = t
		break
	}

	var engine output.ResolutionEngine
	if llmClient != nil {
		var engineErr error
		engine, engineErr = wireEngine(env.ResolutionEngine, llmClient, primaryWorkspace, jobQueue, primaryTracker, logger, agentModels)
		if engineErr != nil {
			logger.Warn("failed to wire engine, agent processing disabled", ports.F("error", engineErr.Error()))
		} else {
			logger.Info("resolution engine selected", ports.F("engine", env.ResolutionEngine))
		}
	} else {
		logger.Warn("no LLM client configured, agent processing disabled")
	}

	// 11. Use cases
	internalIssueRepo := sqlitebuiltinissue.New(db.DB())
	commentRepo := sqlitebuiltinissue.NewCommentRepository(db.DB())
	processIssue := usecases.NewProcessIssueMultiProject(engine, jobQueue, workspaces, projectRepos, trackers, registry, issueStore, llmClient, logger, newTools, newMultiRepoTools, usecases.EscalationConfig{})
	processIssue.SetInternalRepo(internalIssueRepo)
	processIssue.SetCommentRepo(commentRepo)
	syncIssues := usecases.NewSyncIssuesMultiProject(trackers, trackerInternalIDs, registry, issueStore, jobQueue, logger)
	syncIssues.SetInternalRepo(internalIssueRepo)

	// 12. Workers
	issueWorker := workers.NewIssueWorker(jobQueue, processIssue, logger, defaultConcurrency)

	// Wire stale reclaim → cancel in-flight jobs in the worker.
	syncIssues.SetOnReclaim(func(jobIDs []string) {
		for _, id := range jobIDs {
			issueWorker.CancelJob(id)
		}
	})

	syncWorker := workers.NewSyncWorkerMultiProject(syncIssues, defaultAgentID, defaultSyncInterval, logger)

	return &App{
		issueWorker: issueWorker,
		syncWorker:  syncWorker,
		db:          db,
		mcpProvider: mcpProvider,
		logger:      logger,
	}, nil
}

func seedAccount(db *sqliteinfra.DB) (*ports.Account, error) {
	auth := staticauth.New()
	acct, err := auth.CurrentAccount(context.Background())
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = db.DB().Exec(`
		INSERT INTO accounts (id, name, email, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO NOTHING`,
		acct.ID, acct.Name, acct.Email, now, now,
	)
	if err != nil {
		return nil, err
	}
	return acct, nil
}

func createTracker(t project.IssueTrackerRef, env Env, logger output.Logger, mappings []tracker.FieldMapping) (output.IssueTracker, error) {
	switch t.Type {
	case "notion", "":
		if env.NotionToken == "" {
			return nil, fmt.Errorf("NAOKI_ENVS__NOTION_TOKEN is required for notion tracker")
		}
		notionClient := notioninfra.NewClient(notioninfra.Config{Token: env.NotionToken})

		cfg := buildNotionConfig(t, mappings)
		return notiontracker.NewTracker(notionClient, cfg), nil
	default:
		return nil, fmt.Errorf("unsupported tracker type: %s", t.Type)
	}
}

// buildNotionConfig creates a notiontracker.Config from stored field mappings,
// falling back to DefaultConfig when no mappings exist.
func buildNotionConfig(t project.IssueTrackerRef, mappings []tracker.FieldMapping) notiontracker.Config {
	if len(mappings) == 0 {
		cfg := notiontracker.DefaultConfig()
		cfg.DatabaseID = t.DashboardID
		cfg.ProcessableStatuses = t.ProcessableStatuses
		cfg.AgentAssigneeValue = t.AgentAssigneeValue
		return cfg
	}

	cfg := notiontracker.Config{
		DatabaseID:          t.DashboardID,
		ProcessableStatuses: t.ProcessableStatuses,
		AgentAssigneeValue:  t.AgentAssigneeValue,
		StatusMap:           make(map[string]issue.Status),
		PriorityMap:         make(map[string]issue.Priority),
	}

	for _, fm := range mappings {
		switch fm.InternalField {
		case "title":
			cfg.TitleProperty = fm.ExternalFieldKey
		case "description":
			cfg.DescriptionProperty = fm.ExternalFieldKey
		case "status":
			cfg.StatusProperty = fm.ExternalFieldKey
			cfg.StatusPropertyType = fm.ExternalFieldType
			for _, vm := range fm.ValueMappings {
				cfg.StatusMap[vm.ExternalValue] = issue.Status(vm.InternalValue)
			}
		case "priority":
			cfg.PriorityProperty = fm.ExternalFieldKey
			for _, vm := range fm.ValueMappings {
				cfg.PriorityMap[vm.ExternalValue] = parsePriority(vm.InternalValue)
			}
		case "due_date":
			cfg.DueDateProperty = fm.ExternalFieldKey
		case "assignee":
			cfg.AssigneeProperty = fm.ExternalFieldKey
		}
	}

	cfg.ReverseStatusMap = reverseStatusMap(cfg.StatusMap)
	return cfg
}

func parsePriority(s string) issue.Priority {
	switch s {
	case "0":
		return issue.PriorityLow
	case "1":
		return issue.PriorityMedium
	case "2":
		return issue.PriorityHigh
	case "3":
		return issue.PriorityUrgent
	default:
		return issue.PriorityMedium
	}
}

func reverseStatusMap(m map[string]issue.Status) map[issue.Status]string {
	result := make(map[issue.Status]string, len(m))
	for k, v := range m {
		result[v] = k
	}
	return result
}

// newLLMClient creates the LLM client based on env configuration.
// It returns the client and the model tier map. When NAOKI_ENVS__LLM_PROVIDER
// is set it selects that provider; otherwise it auto-detects from whichever
// API key is present (anthropic > openai > deepseek).
func newLLMClient(env Env) (output.LLMClient, map[string]string) {
	provider := env.LLMProvider
	if provider == "" {
		switch {
		case env.AnthropicAPIKey != "":
			provider = "anthropic"
		case env.OpenAIAPIKey != "":
			provider = "openai"
		case env.DeepSeekAPIKey != "":
			provider = "deepseek"
		default:
			return nil, nil
		}
	}

	switch provider {
	case "anthropic":
		cfg := anthropic.DefaultConfig()
		cfg.APIKey = env.AnthropicAPIKey
		cfg.Timeout = defaultLLMTimeout
		cfg.MaxRetries = defaultMaxRetries
		return anthropic.New(cfg), cfg.Models

	case "openai":
		cfg := openai.DefaultConfig()
		cfg.APIKey = env.OpenAIAPIKey
		cfg.Timeout = defaultLLMTimeout
		cfg.MaxRetries = defaultMaxRetries
		return openai.New(cfg), cfg.Models

	case "deepseek":
		cfg := deepseek.DefaultConfig()
		cfg.APIKey = env.DeepSeekAPIKey
		cfg.Timeout = defaultLLMTimeout
		cfg.MaxRetries = defaultMaxRetries
		return deepseek.New(cfg), cfg.Models

	default:
		return nil, nil
	}
}

// wireEngine creates the resolution engine selected by name.
// An empty name defaults to "muttsu1".
func wireEngine(
	name string,
	llm output.LLMClient,
	workspace output.WorkspaceManager,
	jobQueue output.JobQueue,
	tracker output.IssueTracker,
	logger output.Logger,
	agentModels map[agent.ModelTier]string,
) (output.ResolutionEngine, error) {
	if name == "" {
		name = "muttsu1"
	}
	switch name {
	case "muttsu1":
		return muttsu1.New(
			llm, workspace, jobQueue, tracker, logger,
			muttsu1.DefaultPhaseConfigs(),
			muttsu1.DefaultPipelineConfig(),
			agentModels,
			defaultMaxRetries,
		), nil
	case "hatsu1":
		return hatsu1.New(llm, workspace, jobQueue, logger, hatsu1.DefaultConfig()), nil
	case "hatsu2":
		newCM := func(tokenBudget int64, opts ports.LLMOptions) output.ContextManager {
			return contextmanager.NewManager(llm, contextmanager.DefaultConfig(tokenBudget), opts)
		}
		return hatsu2.New(llm, workspace, jobQueue, logger, hatsu2.DefaultConfig(), newCM), nil
	default:
		return nil, fmt.Errorf("unknown resolution engine: %s", name)
	}
}
