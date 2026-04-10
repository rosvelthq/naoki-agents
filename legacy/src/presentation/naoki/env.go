package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Env holds all environment-derived configuration.
type Env struct {
	NaokiPath         string // root directory (~/.naoki)
	DBPath            string // $NAOKI_PATH/naoki.db
	DeepSeekAPIKey    string
	AnthropicAPIKey   string
	OpenAIAPIKey      string
	LLMProvider       string // "deepseek", "anthropic", "openai" (auto-detected if empty)
	NotionToken       string
	BraveSearchAPIKey string

	DefaultRepoPath    string // where repos get cloned
	DefaultWorktreeDir string // where worktrees are created

	ResolutionEngine string // "muttsu1" (default), "hatsu1", "hatsu2"

	LogLevel string // "debug", "info" (default), "warn", "error"
}

// naokiJSON matches the structure of .naoki.json
type naokiJSON struct {
	DefaultRepositoryPath string `json:"default-repository-path"`
	DefaultWorktreeDir    string `json:"default-worktree-dir"`
}

// LoadEnv reads configuration from environment variables and .naoki.json.
func LoadEnv() Env {
	naokiPath := os.Getenv("NAOKI_PATH")
	if naokiPath == "" {
		home, _ := os.UserHomeDir()
		naokiPath = filepath.Join(home, ".naoki")
	}
	naokiPath = expandTilde(naokiPath)

	env := Env{
		NaokiPath:         naokiPath,
		DBPath:            filepath.Join(naokiPath, "naoki.db"),
		DeepSeekAPIKey:    os.Getenv("NAOKI_ENVS__DEEPSEEK_API_KEY"),
		AnthropicAPIKey:   os.Getenv("NAOKI_ENVS__ANTHROPIC_API_KEY"),
		OpenAIAPIKey:      os.Getenv("NAOKI_ENVS__OPENAI_API_KEY"),
		LLMProvider:       os.Getenv("NAOKI_ENVS__LLM_PROVIDER"),
		NotionToken:       os.Getenv("NAOKI_ENVS__NOTION_TOKEN"),
		BraveSearchAPIKey: os.Getenv("NAOKI_ENVS__BRAVE_SEARCH_API_KEY"),
		ResolutionEngine:  os.Getenv("NAOKI_ENVS__RESOLUTION_ENGINE"),
		LogLevel:          os.Getenv("NAOKI_ENVS__LOG_LEVEL"),
	}

	// Load .naoki.json for path configuration
	if cfg, err := loadNaokiJSON(naokiPath); err == nil {
		env.DefaultRepoPath = cfg.DefaultRepositoryPath
		env.DefaultWorktreeDir = cfg.DefaultWorktreeDir
	}

	return env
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

// createDefaultNaokiJSON writes a default .naoki.json and returns its content.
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

// ResolveTemplatePath expands {{NAOKI_PATH}}, {{NAOKI_ROOT}} and {{USER}} in a path template.
func (e Env) ResolveTemplatePath(tmpl, userEmail string) string {
	s := tmpl
	s = strings.ReplaceAll(s, "{{NAOKI_PATH}}", e.NaokiPath)
	s = strings.ReplaceAll(s, "{{NAOKI_ROOT}}", e.NaokiPath)
	s = strings.ReplaceAll(s, "{{USER}}", userEmail)
	return s
}

func expandTilde(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[2:])
	}
	return path
}
