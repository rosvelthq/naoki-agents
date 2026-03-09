package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"naokiagents/core/application/dto"
	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

// pipelineState carries data between pipeline phases.
type pipelineState struct {
	IssueContext    issue.IssueContext   `json:"issue_context"`
	ExplorationNotes dto.ExplorationNotes `json:"exploration_notes"`
	ProblemSummary  dto.ProblemSummary   `json:"problem_summary"`
	SolutionPlan    dto.SolutionPlan     `json:"solution_plan"`
}

// Pipeline orchestrates the full issue processing pipeline through all phases.
type Pipeline struct {
	llm       ports.LLMClient
	tools     ports.ToolProvider
	workspace ports.WorkspaceManager
	logger    ports.Logger
	config    PipelineConfig
	models    map[agent.ModelTier]string
}

// NewPipeline creates a new Pipeline.
func NewPipeline(
	llm ports.LLMClient,
	tools ports.ToolProvider,
	workspace ports.WorkspaceManager,
	logger ports.Logger,
	config PipelineConfig,
	models map[agent.ModelTier]string,
) *Pipeline {
	return &Pipeline{
		llm:       llm,
		tools:     tools,
		workspace: workspace,
		logger:    logger,
		config:    config,
		models:    models,
	}
}

// Run orchestrates the full pipeline for a job.
func (p *Pipeline) Run(ctx context.Context, j *job.Job, iss issue.Issue) (dto.ExecutionResult, error) {
	logger := p.logger.WithJob(j.ID)

	result := dto.ExecutionResult{
		JobID: j.ID,
	}

	// Restore state from checkpoint if resuming
	state := pipelineState{}
	startPhase := j.Phase
	if j.Checkpoint != nil && j.Checkpoint.PlanSnapshot != "" {
		if err := json.Unmarshal([]byte(j.Checkpoint.PlanSnapshot), &state); err != nil {
			logger.Warn("failed to restore checkpoint state", ports.F("error", err.Error()))
		}
	}

	verifyRetries := 0
	phases := job.Phases()

	// Find starting index
	startIdx := 0
	for i, phase := range phases {
		if phase == startPhase {
			startIdx = i
			break
		}
	}

	for i := startIdx; i < len(phases); i++ {
		phase := phases[i]

		// Check context cancellation between phases
		if err := ctx.Err(); err != nil {
			return result, fmt.Errorf("pipeline cancelled: %w", err)
		}

		phaseConfig, ok := p.config.Phases[phase]
		if !ok {
			return result, fmt.Errorf("no config for phase %s", phase)
		}

		j.Phase = phase
		logger = logger.WithPhase(phase)
		logger.Info("starting phase")

		var tokensUsed int64
		var phaseErr error

		switch phase {
		case job.PhaseIngestion:
			tokensUsed, phaseErr = p.runIngestion(ctx, j, iss, &state, phaseConfig, logger)

		case job.PhaseExploration:
			tokensUsed, phaseErr = p.runExploration(ctx, &state, phaseConfig, logger, p.config.TokenBudgetPerJob-j.TokensUsed)

		case job.PhaseSynthesis:
			tokensUsed, phaseErr = p.runSynthesis(ctx, &state, phaseConfig, logger)

		case job.PhasePlanning:
			tokensUsed, phaseErr = p.runPlanning(ctx, &state, phaseConfig, logger)

		case job.PhaseImplementation:
			tokensUsed, phaseErr = p.runImplementation(ctx, &state, phaseConfig, logger, p.config.TokenBudgetPerJob-j.TokensUsed)

		case job.PhaseVerification:
			tokensUsed, phaseErr = p.runVerification(ctx, &state, phaseConfig, logger, p.config.TokenBudgetPerJob-j.TokensUsed)
		}

		// Handle verification failure with retry
		if phaseErr != nil {
			var vfErr *VerificationFailedError
			if errors.As(phaseErr, &vfErr) && verifyRetries < p.config.MaxVerifyRetries {
				verifyRetries++
				logger.Info("verification failed, retrying from planning",
					ports.F("retry", verifyRetries),
					ports.F("issues", vfErr.Result.Issues))

				if err := j.ResetToPlanning(); err != nil {
					return result, fmt.Errorf("reset to planning: %w", err)
				}

				// Track the verification tokens before retrying
				if tokensUsed > 0 {
					if err := j.AddTokens(tokensUsed, p.config.TokenBudgetPerJob); err != nil {
						return result, fmt.Errorf("token budget exceeded: %w", err)
					}
				}

				p.saveCheckpoint(j, &state, phase)

				// Find planning phase index and jump back
				for pi, pp := range phases {
					if pp == job.PhasePlanning {
						i = pi - 1 // will be incremented by the for loop
						break
					}
				}
				continue
			}

			return result, fmt.Errorf("phase %s failed: %w", phase, phaseErr)
		}

		// Track tokens
		if tokensUsed > 0 {
			if err := j.AddTokens(tokensUsed, p.config.TokenBudgetPerJob); err != nil {
				return result, fmt.Errorf("token budget exceeded at phase %s: %w", phase, err)
			}
		}

		result.PhasesCompleted = append(result.PhasesCompleted, phase)
		result.TokensUsed = j.TokensUsed

		// Persist checkpoint
		p.saveCheckpoint(j, &state, phase)

		logger.Info("phase completed", ports.F("tokens_used", tokensUsed))
	}

	result.Status = job.StatusCompleted
	return result, nil
}

func (p *Pipeline) runIngestion(
	ctx context.Context,
	j *job.Job,
	iss issue.Issue,
	state *pipelineState,
	config PhaseConfig,
	logger ports.Logger,
) (int64, error) {
	ingResult, err := RunIngestion(ctx, iss, p.llm, logger, config, p.models)
	if err != nil {
		return 0, err
	}

	if ingResult.ShouldReturn {
		if err := j.Return(ingResult.ReturnReason); err != nil {
			return 0, fmt.Errorf("return job: %w", err)
		}
		return 0, fmt.Errorf("issue returned: %s", ingResult.ReturnReason)
	}

	state.IssueContext = ingResult.IssueContext
	return 0, nil
}

func (p *Pipeline) runExploration(
	ctx context.Context,
	state *pipelineState,
	config PhaseConfig,
	logger ports.Logger,
	tokenBudget int64,
) (int64, error) {
	runner := NewAgentRunner(p.llm, p.tools, logger, RunnerConfig{
		MaxIterations:  config.MaxIterations,
		MaxToolRetries: 2,
		LLMTimeout:     120 * time.Second,
		ToolTimeout:    30 * time.Second,
		PhaseTimeout:   config.Timeout,
		TokenBudget:    tokenBudget,
	}, p.models)

	tools := p.tools.ListTools()
	notes, tokensUsed, err := RunExploration(ctx, state.IssueContext, runner, tools, config)
	if err != nil {
		return tokensUsed, err
	}
	state.ExplorationNotes = notes
	return tokensUsed, nil
}

func (p *Pipeline) runSynthesis(
	ctx context.Context,
	state *pipelineState,
	config PhaseConfig,
	logger ports.Logger,
) (int64, error) {
	summary, tokensUsed, err := RunSynthesis(
		ctx, state.IssueContext, state.ExplorationNotes,
		p.llm, logger, config, p.models,
	)
	if err != nil {
		return tokensUsed, err
	}
	state.ProblemSummary = summary
	return tokensUsed, nil
}

func (p *Pipeline) runPlanning(
	ctx context.Context,
	state *pipelineState,
	config PhaseConfig,
	logger ports.Logger,
) (int64, error) {
	plan, tokensUsed, err := RunPlanning(
		ctx, state.ProblemSummary, state.ExplorationNotes,
		p.llm, logger, config, p.models,
	)
	if err != nil {
		return tokensUsed, err
	}
	state.SolutionPlan = plan
	return tokensUsed, nil
}

func (p *Pipeline) runImplementation(
	ctx context.Context,
	state *pipelineState,
	config PhaseConfig,
	logger ports.Logger,
	tokenBudget int64,
) (int64, error) {
	runner := NewAgentRunner(p.llm, p.tools, logger, RunnerConfig{
		MaxIterations:  config.MaxIterations,
		MaxToolRetries: 2,
		LLMTimeout:     120 * time.Second,
		ToolTimeout:    30 * time.Second,
		PhaseTimeout:   config.Timeout,
		TokenBudget:    tokenBudget,
	}, p.models)

	tools := p.tools.ListTools()
	tokensUsed, err := RunImplementation(ctx, state.SolutionPlan, runner, tools, config)
	return tokensUsed, err
}

func (p *Pipeline) runVerification(
	ctx context.Context,
	state *pipelineState,
	config PhaseConfig,
	logger ports.Logger,
	tokenBudget int64,
) (int64, error) {
	runner := NewAgentRunner(p.llm, p.tools, logger, RunnerConfig{
		MaxIterations:  config.MaxIterations,
		MaxToolRetries: 2,
		LLMTimeout:     120 * time.Second,
		ToolTimeout:    30 * time.Second,
		PhaseTimeout:   config.Timeout,
		TokenBudget:    tokenBudget,
	}, p.models)

	tools := p.tools.ListTools()
	vr, tokensUsed, err := RunVerification(ctx, state.SolutionPlan, runner, tools, config)
	if err != nil {
		return tokensUsed, err
	}

	if !vr.Passed {
		return tokensUsed, &VerificationFailedError{Result: vr}
	}

	return tokensUsed, nil
}

func (p *Pipeline) saveCheckpoint(j *job.Job, state *pipelineState, phase job.Phase) {
	snapshot, _ := json.Marshal(state)
	j.SetCheckpoint(job.Checkpoint{
		Phase:        phase,
		PlanSnapshot: string(snapshot),
		Timestamp:    time.Now(),
	})
}

// VerificationFailedError indicates verification did not pass.
type VerificationFailedError struct {
	Result dto.VerificationResult
}

func (e *VerificationFailedError) Error() string {
	return fmt.Sprintf("verification failed: %v", e.Result.Issues)
}
