package services

import (
	"context"
	"fmt"
	"time"

	"naokiagents/core/application/dto"
	"naokiagents/core/domain/agent"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

// Pipeline orchestrates the 6-phase agentic pipeline that processes an issue
// from ingestion through verification. It handles phase transitions, checkpointing,
// and retry loops when verification fails.
type Pipeline struct {
	llm         ports.LLMClient
	tools       ports.ToolProvider
	workspace   ports.WorkspaceManager
	jobQueue    ports.JobQueue
	logger      ports.Logger
	configs     map[job.Phase]PhaseConfig
	agentModels map[agent.ModelTier]string
	maxRetries  int
}

func NewPipeline(
	llm ports.LLMClient,
	tools ports.ToolProvider,
	workspace ports.WorkspaceManager,
	jobQueue ports.JobQueue,
	logger ports.Logger,
	configs map[job.Phase]PhaseConfig,
	agentModels map[agent.ModelTier]string,
	maxRetries int,
) *Pipeline {
	return &Pipeline{
		llm:         llm,
		tools:       tools,
		workspace:   workspace,
		jobQueue:    jobQueue,
		logger:      logger,
		configs:     configs,
		agentModels: agentModels,
		maxRetries:  maxRetries,
	}
}

func (p *Pipeline) Run(ctx context.Context, j *job.Job, issCtx issue.IssueContext) (dto.ExecutionResult, error) {
	logger := p.logger.WithJob(j.ID)

	result := dto.ExecutionResult{
		JobID: j.ID,
	}

	// Resumability: start from checkpoint phase if available
	startPhase := j.Phase
	if j.Checkpoint != nil {
		startPhase = j.Checkpoint.Phase
		logger.Info("resuming from checkpoint", ports.F("phase", string(startPhase)))
	}

	var (
		explorationNotes dto.ExplorationNotes
		problemSummary   dto.ProblemSummary
		solutionPlan     dto.SolutionPlan
		implSummary      string
	)

	phases := job.Phases()
	startIdx := startPhase.Index()

	for i := startIdx; i < len(phases); i++ {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}

		phase := phases[i]
		j.Phase = phase
		phaseLogger := logger.WithPhase(phase)

		if err := p.jobQueue.Update(ctx, j); err != nil {
			return result, fmt.Errorf("update job phase: %w", err)
		}

		phaseLogger.Info("entering phase")

		var phaseErr error

		switch phase {
		case job.PhaseIngestion:
			issCtx, phaseErr = p.runIngestion(ctx, phaseLogger, issCtx)

		case job.PhaseExploration:
			explorationNotes, phaseErr = p.runExploration(ctx, phaseLogger, issCtx)

		case job.PhaseSynthesis:
			problemSummary, phaseErr = p.runSynthesis(ctx, phaseLogger, issCtx, explorationNotes)

		case job.PhasePlanning:
			solutionPlan, phaseErr = p.runPlanning(ctx, phaseLogger, problemSummary, explorationNotes)

		case job.PhaseImplementation:
			implSummary, phaseErr = p.runImplementation(ctx, phaseLogger, solutionPlan)

		case job.PhaseVerification:
			var vr dto.VerificationResult
			vr, phaseErr = p.runVerification(ctx, phaseLogger, solutionPlan, implSummary)
			if phaseErr == nil && !vr.Passed {
				if j.RetryCount < p.maxRetries {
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
					phaseErr = fmt.Errorf("verification failed after %d retries: %v", p.maxRetries, vr.Issues)
				}
			}
		}

		if phaseErr != nil {
			result.Errors = append(result.Errors, phaseErr.Error())
			result.Status = job.StatusFailed
			return result, phaseErr
		}

		result.PhasesCompleted = append(result.PhasesCompleted, phase)

		p.checkpoint(j, phase, solutionPlan)
		if err := p.jobQueue.Update(ctx, j); err != nil {
			return result, fmt.Errorf("persist checkpoint: %w", err)
		}
	}

	result.Status = job.StatusCompleted
	result.TokensUsed = j.TokensUsed
	return result, nil
}

func (p *Pipeline) resolveOpts(phase job.Phase) ports.LLMOptions {
	cfg := p.configs[phase]
	return ports.LLMOptions{
		Model: ResolveModel(cfg.ModelTier, p.agentModels),
	}
}

func (p *Pipeline) runIngestion(ctx context.Context, logger ports.Logger, issCtx issue.IssueContext) (issue.IssueContext, error) {
	if issCtx.RawIssue == nil {
		return issCtx, fmt.Errorf("ingestion: raw issue is nil")
	}
	cfg := p.configs[job.PhaseIngestion]
	runner := NewIngestionRunner(p.llm, logger, cfg, p.resolveOpts(job.PhaseIngestion))
	return runner.Run(ctx, *issCtx.RawIssue)
}

func (p *Pipeline) runExploration(ctx context.Context, logger ports.Logger, issCtx issue.IssueContext) (dto.ExplorationNotes, error) {
	cfg := p.configs[job.PhaseExploration]
	runnerCfg := RunnerConfig{
		MaxIterations:  cfg.MaxIterations,
		MaxToolRetries: 3,
		LLMTimeout:     2 * time.Minute,
		ToolTimeout:    30 * time.Second,
		PhaseTimeout:   cfg.Timeout,
		TokenBudget:    50_000,
	}
	agentRunner := NewAgentRunner(p.llm, p.tools, logger, runnerCfg)
	runner := NewExplorationRunner(agentRunner, p.tools, logger, cfg, p.resolveOpts(job.PhaseExploration))
	return runner.Run(ctx, issCtx)
}

func (p *Pipeline) runSynthesis(ctx context.Context, logger ports.Logger, issCtx issue.IssueContext, notes dto.ExplorationNotes) (dto.ProblemSummary, error) {
	cfg := p.configs[job.PhaseSynthesis]
	runner := NewSynthesisRunner(p.llm, logger, cfg, p.resolveOpts(job.PhaseSynthesis))
	return runner.Run(ctx, issCtx, notes)
}

func (p *Pipeline) runPlanning(ctx context.Context, logger ports.Logger, summary dto.ProblemSummary, notes dto.ExplorationNotes) (dto.SolutionPlan, error) {
	cfg := p.configs[job.PhasePlanning]
	runner := NewPlanningRunner(p.llm, logger, cfg, p.resolveOpts(job.PhasePlanning))
	return runner.Run(ctx, summary, notes)
}

func (p *Pipeline) runImplementation(ctx context.Context, logger ports.Logger, plan dto.SolutionPlan) (string, error) {
	cfg := p.configs[job.PhaseImplementation]
	runnerCfg := RunnerConfig{
		MaxIterations:  cfg.MaxIterations,
		MaxToolRetries: 3,
		LLMTimeout:     2 * time.Minute,
		ToolTimeout:    30 * time.Second,
		PhaseTimeout:   cfg.Timeout,
		TokenBudget:    100_000,
	}
	agentRunner := NewAgentRunner(p.llm, p.tools, logger, runnerCfg)
	runner := NewImplementationRunner(agentRunner, p.tools, logger, cfg, p.resolveOpts(job.PhaseImplementation))
	return runner.Run(ctx, plan)
}

func (p *Pipeline) runVerification(ctx context.Context, logger ports.Logger, plan dto.SolutionPlan, implSummary string) (dto.VerificationResult, error) {
	cfg := p.configs[job.PhaseVerification]
	runnerCfg := RunnerConfig{
		MaxIterations:  cfg.MaxIterations,
		MaxToolRetries: 3,
		LLMTimeout:     2 * time.Minute,
		ToolTimeout:    30 * time.Second,
		PhaseTimeout:   cfg.Timeout,
		TokenBudget:    50_000,
	}
	agentRunner := NewAgentRunner(p.llm, p.tools, logger, runnerCfg)
	runner := NewVerificationRunner(agentRunner, p.tools, logger, cfg, p.resolveOpts(job.PhaseVerification))
	return runner.Run(ctx, plan, implSummary)
}

func (p *Pipeline) checkpoint(j *job.Job, phase job.Phase, plan dto.SolutionPlan) {
	planSnapshot := ""
	if len(plan.Steps) > 0 {
		planSnapshot = formatPlan(plan)
	}
	j.SetCheckpoint(job.Checkpoint{
		Phase:        phase,
		PlanSnapshot: planSnapshot,
		Timestamp:    time.Now(),
	})
}
