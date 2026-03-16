package services

import "time"

type RunnerConfig struct {
	MaxIterations  int
	MaxToolRetries int
	LLMTimeout     time.Duration
	ToolTimeout    time.Duration
	PhaseTimeout   time.Duration
	TokenBudget    int64
}

func DefaultRunnerConfig() RunnerConfig {
	return RunnerConfig{
		MaxIterations:  25,
		MaxToolRetries: 3,
		LLMTimeout:     2 * time.Minute,
		ToolTimeout:    30 * time.Second,
		PhaseTimeout:   10 * time.Minute,
		TokenBudget:    200_000,
	}
}
