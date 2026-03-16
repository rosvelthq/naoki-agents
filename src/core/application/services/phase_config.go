package services

import (
	"time"

	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
)

type PhaseConfig struct {
	ModelTier            agent.ModelTier
	MaxIterations        int
	Timeout              time.Duration
	TokenBudget          int64
	AllowedTools         []string // empty slice means "all tools allowed"
	SystemPromptTemplate string
}

func (c PhaseConfig) AllToolsAllowed() bool {
	return len(c.AllowedTools) == 0
}

func (c PhaseConfig) IsToolAllowed(name string) bool {
	if c.AllToolsAllowed() {
		return true
	}
	for _, t := range c.AllowedTools {
		if t == name {
			return true
		}
	}
	return false
}

// FilterTools returns only the tools permitted by this phase config.
func (c PhaseConfig) FilterTools(all []tool.Tool) []tool.Tool {
	if c.AllToolsAllowed() {
		return all
	}
	var filtered []tool.Tool
	for _, t := range all {
		if c.IsToolAllowed(t.Name) {
			filtered = append(filtered, t)
		}
	}
	return filtered
}

// ResolveModel returns the concrete model name for a given tier.
func ResolveModel(tier agent.ModelTier, models map[agent.ModelTier]string) string {
	if m, ok := models[tier]; ok {
		return m
	}
	switch tier {
	case agent.TierHeavy:
		return "deepseek-reasoner"
	default:
		return "deepseek-chat"
	}
}

func DefaultPhaseConfigs() map[job.Phase]PhaseConfig {
	return map[job.Phase]PhaseConfig{
		job.PhaseIngestion: {
			ModelTier:     agent.TierLight,
			MaxIterations: 1,
			Timeout:       2 * time.Minute,
			TokenBudget:   0, // no agent loop
			AllowedTools:  []string{},
		},
		job.PhaseExploration: {
			ModelTier:     agent.TierMedium,
			MaxIterations: 20,
			Timeout:       10 * time.Minute,
			TokenBudget:   200_000,
			AllowedTools:  []string{"read_file", "list_dir", "search_files", "find_files"},
		},
		job.PhaseSynthesis: {
			ModelTier:     agent.TierMedium,
			MaxIterations: 1,
			Timeout:       2 * time.Minute,
			TokenBudget:   0, // no agent loop
			AllowedTools:  []string{},
		},
		job.PhasePlanning: {
			ModelTier:     agent.TierMedium,
			MaxIterations: 1,
			Timeout:       3 * time.Minute,
			TokenBudget:   0, // no agent loop
			AllowedTools:  []string{},
		},
		job.PhaseImplementation: {
			ModelTier:     agent.TierHeavy,
			MaxIterations: 50,
			Timeout:       20 * time.Minute,
			TokenBudget:   500_000,
			AllowedTools:  []string{"read_file", "write_file", "edit_file", "git_commit", "shell_exec"},
		},
		job.PhaseVerification: {
			ModelTier:     agent.TierMedium,
			MaxIterations: 10,
			Timeout:       5 * time.Minute,
			TokenBudget:   200_000,
			AllowedTools:  []string{"read_file", "shell_exec"},
		},
	}
}
