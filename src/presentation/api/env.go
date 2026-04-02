package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type Env struct {
	NaokiPath         string
	DBPath            string
	DeepSeekAPIKey    string
	AnthropicAPIKey   string
	OpenAIAPIKey      string
	LLMProvider       string // "deepseek", "anthropic", "openai" (auto-detected if empty)
	NotionToken       string
	BraveSearchAPIKey string

	DefaultRepoPath    string
	DefaultWorktreeDir string

	ResolutionEngine string // "muttsu1" (default), "hatsu1", "hatsu2"
	APIAddr          string
}

type naokiJSON struct {
	DefaultRepositoryPath string `json:"default-repository-path"`
	DefaultWorktreeDir    string `json:"default-worktree-dir"`
}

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
		APIAddr:           os.Getenv("NAOKI_API_ADDR"),
	}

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
