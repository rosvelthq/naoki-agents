package muttsu1

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

var _ ports.ResolutionEngine = (*Engine)(nil)

// Engine orchestrates the 6-phase agentic pipeline that processes an issue
// from ingestion through verification. It handles phase transitions, checkpointing,
// and retry loops when verification fails.
type Engine struct {
	llm         ports.LLMClient
	workspace   ports.WorkspaceManager
	jobQueue    ports.JobQueue
	logger      ports.Logger
	configs     map[job.Phase]PhaseConfig
	agentModels map[agent.ModelTier]string
	maxRetries  int
}

func New(
	llm ports.LLMClient,
	workspace ports.WorkspaceManager,
	jobQueue ports.JobQueue,
	logger ports.Logger,
	configs map[job.Phase]PhaseConfig,
	agentModels map[agent.ModelTier]string,
	maxRetries int,
) *Engine {
	return &Engine{
		llm:         llm,
		workspace:   workspace,
		jobQueue:    jobQueue,
		logger:      logger,
		configs:     configs,
		agentModels: agentModels,
		maxRetries:  maxRetries,
	}
}

func (e *Engine) Run(ctx context.Context, j *job.Job, issCtx issue.IssueContext, tools ports.ToolProvider) (ports.ExecutionResult, error) {
	logger := e.logger.WithJob(j.ID)

	result := ports.ExecutionResult{}

	// Internal tracking for phases completed and errors
	var phasesCompleted []job.Phase
	var errs []string

	// Resumability: start from checkpoint phase if available
	startPhase := j.Phase
	if j.Checkpoint != nil {
		startPhase = j.Checkpoint.Phase
		logger.Info("resuming from checkpoint", ports.F("phase", string(startPhase)))
	}

	var (
		explorationNotes ExplorationNotes
		problemSummary   ProblemSummary
		solutionPlan     SolutionPlan
		implSummary      string
	)

	if j.Checkpoint != nil {
		solutionPlan, explorationNotes, problemSummary, implSummary = e.restoreFromCheckpoint(j.Checkpoint, logger)
	}

	phases := job.Phases()
	startIdx := startPhase.Index()

	for i := startIdx; i < len(phases); i++ {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}

		phase := phases[i]
		j.Phase = phase
		phaseLogger := logger.WithPhase(phase)

		if err := e.jobQueue.Update(ctx, j); err != nil {
			return result, fmt.Errorf("update job phase: %w", err)
		}

		phaseLogger.Info("entering phase")

		var phaseErr error

		switch phase {
		case job.PhaseIngestion:
			issCtx, phaseErr = e.runIngestion(ctx, phaseLogger, issCtx)

		case job.PhaseExploration:
			explorationNotes, phaseErr = e.runExploration(ctx, phaseLogger, issCtx, tools)

		case job.PhaseSynthesis:
			problemSummary, phaseErr = e.runSynthesis(ctx, phaseLogger, issCtx, explorationNotes)

		case job.PhasePlanning:
			solutionPlan, phaseErr = e.runPlanning(ctx, phaseLogger, problemSummary, explorationNotes)

		case job.PhaseImplementation:
			implSummary, phaseErr = e.runImplementation(ctx, phaseLogger, solutionPlan, tools)

		case job.PhaseVerification:
			var vr VerificationResult
			vr, phaseErr = e.runVerification(ctx, phaseLogger, solutionPlan, implSummary, tools)
			if phaseErr == nil && !vr.Passed {
				if j.RetryCount < e.maxRetries {
					j.RetryCount++
					if resetErr := j.ResetToPlanning(); resetErr != nil {
						phaseErr = fmt.Errorf("reset to planning: %w", resetErr)
					} else {
						phaseLogger.Info("verification failed, retrying from planning",
							ports.F("retry", j.RetryCount),
							ports.F("issues", vr.Issues),
						)
						i = job.PhasePlanning.Index() - 1 // loop increment brings us to planning
						continue
					}
				} else {
					phaseErr = fmt.Errorf("verification failed after %d retries: %v", e.maxRetries, vr.Issues)
				}
			}
		}

		if phaseErr != nil {
			errs = append(errs, phaseErr.Error())
			result.Status = job.StatusFailed
			return result, phaseErr
		}

		phasesCompleted = append(phasesCompleted, phase)

		e.checkpoint(j, phase, solutionPlan, explorationNotes, problemSummary, implSummary)
		if err := e.jobQueue.Update(ctx, j); err != nil {
			return result, fmt.Errorf("persist checkpoint: %w", err)
		}
	}

	result.Status = job.StatusCompleted
	result.TokensUsed = j.TokensUsed
	return result, nil
}

func (e *Engine) resolveOpts(phase job.Phase) ports.LLMOptions {
	cfg := e.configs[phase]
	return ports.LLMOptions{
		Model: ResolveModel(cfg.ModelTier, e.agentModels),
	}
}

func (e *Engine) runIngestion(ctx context.Context, logger ports.Logger, issCtx issue.IssueContext) (issue.IssueContext, error) {
	if issCtx.RawIssue == nil {
		return issCtx, fmt.Errorf("ingestion: raw issue is nil")
	}
	cfg := e.configs[job.PhaseIngestion]
	runner := NewIngestionRunner(e.llm, logger, cfg, e.resolveOpts(job.PhaseIngestion))
	return runner.Run(ctx, *issCtx.RawIssue)
}

func (e *Engine) runExploration(ctx context.Context, logger ports.Logger, issCtx issue.IssueContext, tools ports.ToolProvider) (ExplorationNotes, error) {
	cfg := e.configs[job.PhaseExploration]
	runnerCfg := RunnerConfig{
		MaxIterations:  cfg.MaxIterations,
		MaxToolRetries: 3,
		LLMTimeout:     2 * time.Minute,
		ToolTimeout:    30 * time.Second,
		PhaseTimeout:   cfg.Timeout,
		TokenBudget:    cfg.TokenBudget,
	}
	agentRunner := NewAgentRunner(e.llm, tools, logger, runnerCfg)
	runner := NewExplorationRunner(agentRunner, tools, logger, cfg, e.resolveOpts(job.PhaseExploration))
	return runner.Run(ctx, issCtx)
}

func (e *Engine) runSynthesis(ctx context.Context, logger ports.Logger, issCtx issue.IssueContext, notes ExplorationNotes) (ProblemSummary, error) {
	cfg := e.configs[job.PhaseSynthesis]
	runner := NewSynthesisRunner(e.llm, logger, cfg, e.resolveOpts(job.PhaseSynthesis))
	return runner.Run(ctx, issCtx, notes)
}

func (e *Engine) runPlanning(ctx context.Context, logger ports.Logger, summary ProblemSummary, notes ExplorationNotes) (SolutionPlan, error) {
	cfg := e.configs[job.PhasePlanning]
	runner := NewPlanningRunner(e.llm, logger, cfg, e.resolveOpts(job.PhasePlanning))
	return runner.Run(ctx, summary, notes)
}

func (e *Engine) runImplementation(ctx context.Context, logger ports.Logger, plan SolutionPlan, tools ports.ToolProvider) (string, error) {
	cfg := e.configs[job.PhaseImplementation]
	runnerCfg := RunnerConfig{
		MaxIterations:  cfg.MaxIterations,
		MaxToolRetries: 3,
		LLMTimeout:     2 * time.Minute,
		ToolTimeout:    30 * time.Second,
		PhaseTimeout:   cfg.Timeout,
		TokenBudget:    cfg.TokenBudget,
	}
	agentRunner := NewAgentRunner(e.llm, tools, logger, runnerCfg)
	runner := NewImplementationRunner(agentRunner, tools, logger, cfg, e.resolveOpts(job.PhaseImplementation))
	return runner.Run(ctx, plan)
}

func (e *Engine) runVerification(ctx context.Context, logger ports.Logger, plan SolutionPlan, implSummary string, tools ports.ToolProvider) (VerificationResult, error) {
	cfg := e.configs[job.PhaseVerification]
	runner := NewVerificationRunner(e.llm, tools, logger, cfg, e.resolveOpts(job.PhaseVerification))
	return runner.Run(ctx, plan, implSummary)
}

func (e *Engine) checkpoint(j *job.Job, phase job.Phase, plan SolutionPlan, notes ExplorationNotes, summary ProblemSummary, implSummary string) {
	planJSON, _ := json.Marshal(plan)

	state := intermediateState{
		ExplorationNotes: notes,
		ProblemSummary:   summary,
		ImplSummary:      implSummary,
	}
	progressJSON, _ := json.Marshal(state)

	j.SetCheckpoint(job.Checkpoint{
		Phase:           phase,
		PlanSnapshot:    string(planJSON),
		ProgressSummary: string(progressJSON),
		Timestamp:       time.Now(),
	})
}

func (e *Engine) restoreFromCheckpoint(cp *job.Checkpoint, logger ports.Logger) (SolutionPlan, ExplorationNotes, ProblemSummary, string) {
	var plan SolutionPlan
	var state intermediateState

	if cp.PlanSnapshot != "" {
		if err := json.Unmarshal([]byte(cp.PlanSnapshot), &plan); err != nil {
			logger.Warn("failed to restore plan from checkpoint", ports.F("error", err.Error()))
		}
	}

	if cp.ProgressSummary != "" {
		if err := json.Unmarshal([]byte(cp.ProgressSummary), &state); err != nil {
			logger.Warn("failed to restore state from checkpoint", ports.F("error", err.Error()))
		}
	}

	return plan, state.ExplorationNotes, state.ProblemSummary, state.ImplSummary
}
