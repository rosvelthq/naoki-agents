package services

import "time"

// RunnerConfig controls the agent runner loop behavior.
type RunnerConfig struct {
	MaxIterations int
	MaxToolRetries int
	LLMTimeout    time.Duration
	ToolTimeout   time.Duration
	PhaseTimeout  time.Duration
	TokenBudget   int64
}

// DefaultRunnerConfig returns sensible defaults for the agent runner.
func DefaultRunnerConfig() RunnerConfig {
	return RunnerConfig{
		MaxIterations:  30,
		MaxToolRetries: 2,
		LLMTimeout:     120 * time.Second,
		ToolTimeout:    30 * time.Second,
		PhaseTimeout:   10 * time.Minute,
		TokenBudget:    500_000,
	}
}
