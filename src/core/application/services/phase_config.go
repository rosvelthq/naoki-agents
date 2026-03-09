package services

import (
	"time"

	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/job"
)

// PhaseConfig defines the configuration for a single pipeline phase.
type PhaseConfig struct {
	ModelTier    agent.ModelTier
	MaxIterations int
	Timeout      time.Duration
	AllowedTools []string
	SystemPrompt string
}

// PipelineConfig holds configuration for the entire pipeline.
type PipelineConfig struct {
	Phases           map[job.Phase]PhaseConfig
	MaxVerifyRetries int
	TokenBudgetPerJob int64
}

// DefaultPipelineConfig returns default configuration for all phases.
func DefaultPipelineConfig() PipelineConfig {
	return PipelineConfig{
		Phases: map[job.Phase]PhaseConfig{
			job.PhaseIngestion: {
				ModelTier:     agent.TierLight,
				MaxIterations: 5,
				Timeout:       2 * time.Minute,
			},
			job.PhaseExploration: {
				ModelTier:     agent.TierLight,
				MaxIterations: 20,
				Timeout:       10 * time.Minute,
			},
			job.PhaseSynthesis: {
				ModelTier:     agent.TierLight,
				MaxIterations: 5,
				Timeout:       3 * time.Minute,
			},
			job.PhasePlanning: {
				ModelTier:     agent.TierMedium,
				MaxIterations: 5,
				Timeout:       5 * time.Minute,
			},
			job.PhaseImplementation: {
				ModelTier:     agent.TierHeavy,
				MaxIterations: 30,
				Timeout:       10 * time.Minute,
			},
			job.PhaseVerification: {
				ModelTier:     agent.TierMedium,
				MaxIterations: 5,
				Timeout:       5 * time.Minute,
			},
		},
		MaxVerifyRetries:  2,
		TokenBudgetPerJob: 500_000,
	}
}
