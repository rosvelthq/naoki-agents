package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	staticauth "naokiagents/adapters/auth/static"
	platform "naokiagents/adapters/httpapi/platform"
	activityhandler "naokiagents/adapters/httpapi/platform/handlers/activity"
	commentshandler "naokiagents/adapters/httpapi/platform/handlers/comments"
	issueshandler "naokiagents/adapters/httpapi/platform/handlers/issues"
	"naokiagents/adapters/httpapi/platform/handlers/projects"
	sqlitebuiltinissue "naokiagents/adapters/issuetracker/builtin/sqlite"
	"naokiagents/adapters/llmclient/anthropic"
	"naokiagents/adapters/llmclient/deepseek"
	"naokiagents/adapters/llmclient/openai"
	sqliteregistry "naokiagents/adapters/projectregistry/sqlite"
	sqliteschemastore "naokiagents/adapters/schemastore/sqlite"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
	sqliteinfra "naokiagents/infrastructure/sqlite"
)

// ---------------------------------------------------------------------------
// App
// ---------------------------------------------------------------------------

// App holds the running server and its teardown resources.
type App struct {
	Server  *http.Server
	cleanup func()
}

// Close releases all resources owned by the App.
func (a *App) Close() {
	if a.cleanup != nil {
		a.cleanup()
	}
}

// ---------------------------------------------------------------------------
// Bootstrap
// ---------------------------------------------------------------------------

// Bootstrap loads configuration, wires all dependencies, and returns an App
// ready to ListenAndServe.
func Bootstrap() (*App, error) {
	// 1. Config
	cfg := loadConfig()

	// 2. Infrastructure
	if err := os.MkdirAll(cfg.naokiPath, 0o755); err != nil {
		return nil, fmt.Errorf("create naoki path: %w", err)
	}

	db, err := sqliteinfra.Open(cfg.dbPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if err := sqliteinfra.Migrate(db.DB()); err != nil {
		db.Close()
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	acct, err := seedAccount(db)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("seed account: %w", err)
	}

	// 3. Adapters (output ports)
	registry := sqliteregistry.New(db.DB())
	schemaStore := sqliteschemastore.New(db.DB())
	llm, _ := newLLMClient(cfg)
	auth := staticauth.New()

	// 4. HTTP handlers
	issueRepo := sqlitebuiltinissue.New(db.DB())
	commentRepo := sqlitebuiltinissue.NewCommentRepository(db.DB())
	eventStore := sqlitebuiltinissue.NewEventStore(db.DB())

	ih := issueshandler.NewHandler(issueshandler.Config{
		Repo:       issueRepo,
		EventStore: eventStore,
		DB:         db.DB(),
		Logger:     nil,
	})

	ch := commentshandler.NewHandler(commentshandler.Config{
		CommentRepo: commentRepo,
		IssueRepo:   issueRepo,
		EventStore:  eventStore,
		Logger:      nil,
	})

	ah := activityhandler.NewHandler(activityhandler.Config{
		EventStore: eventStore,
	})

	ph := projects.NewHandler(projects.Config{
		Registry:        registry,
		AccountID:       acct.ID,
		UserEmail:       acct.Email,
		DB:              db.DB(),
		SchemaStore:     schemaStore,
		LLM:             llm,
		Logger:          nil,
		DefaultRepoPath: cfg.defaultRepoPath,
		NaokiPath:       cfg.naokiPath,
		NotionToken:     cfg.notionToken,
	})

	// 5. Routes + server
	mux := http.NewServeMux()
	platform.RegisterRoutes(mux, auth, ph, ih, ch, ah)

	addr := cfg.apiAddr
	if addr == "" {
		addr = ":8080"
	}

	srv := platform.NewServer(addr, mux)

	return &App{
		Server:  srv,
		cleanup: func() { db.Close() },
	}, nil
}

// ---------------------------------------------------------------------------
// Config
// ---------------------------------------------------------------------------

const (
	defaultLLMTimeout = 5 * time.Minute
	defaultMaxRetries = 3
)

type config struct {
	naokiPath      string
	dbPath         string
	apiAddr        string
	notionToken    string
	defaultRepoPath string

	// LLM
	llmProvider    string
	anthropicKey   string
	openaiKey      string
	deepseekKey    string
}

type naokiJSON struct {
	DefaultRepositoryPath string `json:"default-repository-path"`
	DefaultWorktreeDir    string `json:"default-worktree-dir"`
}

func loadConfig() config {
	naokiPath := os.Getenv("NAOKI_PATH")
	if naokiPath == "" {
		home, _ := os.UserHomeDir()
		naokiPath = filepath.Join(home, ".naoki")
	}
	naokiPath = expandTilde(naokiPath)

	cfg := config{
		naokiPath:    naokiPath,
		dbPath:       filepath.Join(naokiPath, "naoki.db"),
		apiAddr:      os.Getenv("NAOKI_API_ADDR"),
		notionToken:  os.Getenv("NAOKI_ENVS__NOTION_TOKEN"),
		llmProvider:  os.Getenv("NAOKI_ENVS__LLM_PROVIDER"),
		anthropicKey: os.Getenv("NAOKI_ENVS__ANTHROPIC_API_KEY"),
		openaiKey:    os.Getenv("NAOKI_ENVS__OPENAI_API_KEY"),
		deepseekKey:  os.Getenv("NAOKI_ENVS__DEEPSEEK_API_KEY"),
	}

	if nj, err := loadNaokiJSON(naokiPath); err == nil {
		cfg.defaultRepoPath = nj.DefaultRepositoryPath
	}

	return cfg
}

func loadNaokiJSON(naokiPath string) (naokiJSON, error) {
	cfgPath := filepath.Join(naokiPath, ".naoki.json")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			return createDefaultNaokiJSON(cfgPath)
		}
		return naokiJSON{}, err
	}
	var cfg naokiJSON
	if err := json.Unmarshal(data, &cfg); err != nil {
		return naokiJSON{}, err
	}
	return cfg, nil
}

func createDefaultNaokiJSON(cfgPath string) (naokiJSON, error) {
	cfg := naokiJSON{
		DefaultRepositoryPath: "{{NAOKI_PATH}}/{{USER}}/src/repositories",
		DefaultWorktreeDir:    "{{NAOKI_PATH}}/{{USER}}/src/worktrees",
	}
	data, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		return naokiJSON{}, err
	}
	if err := os.WriteFile(cfgPath, data, 0644); err != nil {
		return naokiJSON{}, err
	}
	return cfg, nil
}

func expandTilde(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[2:])
	}
	return path
}

// ---------------------------------------------------------------------------
// LLM client
// ---------------------------------------------------------------------------

func newLLMClient(cfg config) (output.LLMClient, map[string]string) {
	provider := cfg.llmProvider
	if provider == "" {
		switch {
		case cfg.anthropicKey != "":
			provider = "anthropic"
		case cfg.openaiKey != "":
			provider = "openai"
		case cfg.deepseekKey != "":
			provider = "deepseek"
		default:
			return nil, nil
		}
	}

	switch provider {
	case "anthropic":
		c := anthropic.DefaultConfig()
		c.APIKey = cfg.anthropicKey
		c.Timeout = defaultLLMTimeout
		c.MaxRetries = defaultMaxRetries
		return anthropic.New(c), c.Models

	case "openai":
		c := openai.DefaultConfig()
		c.APIKey = cfg.openaiKey
		c.Timeout = defaultLLMTimeout
		c.MaxRetries = defaultMaxRetries
		return openai.New(c), c.Models

	case "deepseek":
		c := deepseek.DefaultConfig()
		c.APIKey = cfg.deepseekKey
		c.Timeout = defaultLLMTimeout
		c.MaxRetries = defaultMaxRetries
		return deepseek.New(c), c.Models

	default:
		return nil, nil
	}
}

// ---------------------------------------------------------------------------
// Account seed
// ---------------------------------------------------------------------------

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
