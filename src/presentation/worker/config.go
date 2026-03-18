package main

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the top-level configuration for the worker.
type Config struct {
	Agent     AgentConfig     `yaml:"agent"`
	LLM       LLMConfig       `yaml:"llm"`
	Queue     QueueConfig     `yaml:"queue"`
	Tracker   TrackerConfig   `yaml:"tracker"`
	Tools     ToolsConfig     `yaml:"tools"`
	Workspace WorkspaceSettings `yaml:"workspace"`
	Logging   LoggingConfig   `yaml:"logging"`
}

type AgentConfig struct {
	ID           string        `yaml:"id"`
	Concurrency  int           `yaml:"concurrency"`
	MaxRetries   int           `yaml:"max_retries"`
	SyncInterval time.Duration `yaml:"sync_interval"`
}

type LLMConfig struct {
	APIKey       string            `yaml:"api_key"`
	BaseURL      string            `yaml:"base_url"`
	DefaultModel string            `yaml:"default_model"`
	Models       map[string]string `yaml:"models"`
	Timeout      time.Duration     `yaml:"timeout"`
	MaxRetries   int               `yaml:"max_retries"`
}

type QueueConfig struct {
	DBPath string `yaml:"db_path"`
}

type TrackerConfig struct {
	NotionToken         string            `yaml:"notion_token"`
	DatabaseID          string            `yaml:"database_id"`
	AssigneeProperty    string            `yaml:"assignee_property"`
	StatusProperty      string            `yaml:"status_property"`
	PriorityProperty    string            `yaml:"priority_property"`
	TitleProperty       string            `yaml:"title_property"`
	DescriptionProperty string            `yaml:"description_property"`
	DueDateProperty     string            `yaml:"due_date_property"`
	ProcessableStatuses []string          `yaml:"processable_statuses"`
	AgentAssigneeValue  string            `yaml:"agent_assignee_value"`
	StatusMap           map[string]string `yaml:"status_map"`
	PriorityMap         map[string]string `yaml:"priority_map"`
}

type ToolsConfig struct {
	MCP map[string]MCPServerConfig `yaml:"mcp"`
}

type MCPServerConfig struct {
	Command  string            `yaml:"command"`
	Args     []string          `yaml:"args,omitempty"`
	Env      map[string]string `yaml:"env,omitempty"`
	Disabled bool              `yaml:"disabled,omitempty"`
}

type WorkspaceSettings struct {
	RepoPath    string `yaml:"repo_path"`
	WorktreeDir string `yaml:"worktree_dir"`
}

type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

func setDefaults(cfg *Config) {
	if cfg.Agent.Concurrency == 0 {
		cfg.Agent.Concurrency = 1
	}
	if cfg.Agent.MaxRetries == 0 {
		cfg.Agent.MaxRetries = 3
	}
	if cfg.Agent.SyncInterval == 0 {
		cfg.Agent.SyncInterval = 5 * time.Minute
	}

	if cfg.LLM.BaseURL == "" {
		cfg.LLM.BaseURL = "https://api.deepseek.com"
	}
	if cfg.LLM.DefaultModel == "" {
		cfg.LLM.DefaultModel = "deepseek-chat"
	}
	if cfg.LLM.Models == nil {
		cfg.LLM.Models = map[string]string{
			"light":  "deepseek-chat",
			"medium": "deepseek-chat",
			"heavy":  "deepseek-reasoner",
		}
	}
	if cfg.LLM.Timeout == 0 {
		cfg.LLM.Timeout = 2 * time.Minute
	}
	if cfg.LLM.MaxRetries == 0 {
		cfg.LLM.MaxRetries = 3
	}

	if cfg.Workspace.WorktreeDir == "" {
		cfg.Workspace.WorktreeDir = ".worktrees"
	}

	if cfg.Queue.DBPath == "" {
		cfg.Queue.DBPath = "./naoki.db"
	}

	if cfg.Tracker.AssigneeProperty == "" {
		cfg.Tracker.AssigneeProperty = "Assignee"
	}
	if cfg.Tracker.StatusProperty == "" {
		cfg.Tracker.StatusProperty = "Status"
	}
	if cfg.Tracker.PriorityProperty == "" {
		cfg.Tracker.PriorityProperty = "Priority"
	}
	if cfg.Tracker.TitleProperty == "" {
		cfg.Tracker.TitleProperty = "Name"
	}
	if cfg.Tracker.DescriptionProperty == "" {
		cfg.Tracker.DescriptionProperty = "Description"
	}
	if cfg.Tracker.DueDateProperty == "" {
		cfg.Tracker.DueDateProperty = "Due Date"
	}
	if cfg.Tracker.ProcessableStatuses == nil {
		cfg.Tracker.ProcessableStatuses = []string{"To Do"}
	}
	if cfg.Tracker.StatusMap == nil {
		cfg.Tracker.StatusMap = map[string]string{
			"To Do":       "todo",
			"In Progress": "in_progress",
			"Done":        "done",
			"Cancelled":   "cancelled",
		}
	}
	if cfg.Tracker.PriorityMap == nil {
		cfg.Tracker.PriorityMap = map[string]string{
			"Low":    "low",
			"Medium": "medium",
			"High":   "high",
			"Urgent": "urgent",
		}
	}

	if cfg.Logging.Level == "" {
		cfg.Logging.Level = "info"
	}
	if cfg.Logging.Format == "" {
		cfg.Logging.Format = "json"
	}
}

func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("DEEPSEEK_API_KEY"); v != "" {
		cfg.LLM.APIKey = v
	}
	if v := os.Getenv("NOTION_TOKEN"); v != "" {
		cfg.Tracker.NotionToken = v
	}
	if v := os.Getenv("NAOKI_DB_PATH"); v != "" {
		cfg.Queue.DBPath = v
	}
}

func validate(cfg Config) error {
	if cfg.Agent.ID == "" {
		return fmt.Errorf("config: agent.id is required")
	}
	if cfg.LLM.APIKey == "" {
		return fmt.Errorf("config: llm.api_key is required (set DEEPSEEK_API_KEY env var)")
	}
	if cfg.Tracker.NotionToken == "" {
		return fmt.Errorf("config: tracker.notion_token is required (set NOTION_TOKEN env var)")
	}
	if cfg.Tracker.DatabaseID == "" {
		return fmt.Errorf("config: tracker.database_id is required")
	}
	if cfg.Workspace.RepoPath == "" {
		return fmt.Errorf("config: workspace.repo_path is required")
	}
	return nil
}

// LoadConfig reads the YAML config file, applies environment variable overrides,
// sets defaults for unspecified fields, and validates required values.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("config: read file %s: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("config: parse YAML: %w", err)
	}

	applyEnvOverrides(&cfg)
	setDefaults(&cfg)

	if err := validate(cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}
