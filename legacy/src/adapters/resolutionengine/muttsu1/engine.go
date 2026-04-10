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
	"naokiagents/core/ports/output"
)

var _ output.ResolutionEngine = (*Engine)(nil)

// Engine orchestrates the 6-phase agentic pipeline that processes an issue
// from ingestion through verification. It handles phase transitions, checkpointing,
// and retry loops when verification fails.
type Engine struct {
	llm            output.LLMClient
	workspace      output.WorkspaceManager
	jobQueue       output.JobQueue
	tracker        output.IssueTracker
	logger         output.Logger
	configs        map[job.Phase]PhaseConfig
	pipelineConfig PipelineConfig
	agentModels    map[agent.ModelTier]string
	maxRetries     int
}

func New(
	llm output.LLMClient,
	workspace output.WorkspaceManager,
	jobQueue output.JobQueue,
	tracker output.IssueTracker,
	logger output.Logger,
	configs map[job.Phase]PhaseConfig,
	pipelineConfig PipelineConfig,
	agentModels map[agent.ModelTier]string,
	maxRetries int,
) *Engine {
	return &Engine{
		llm:            llm,
		workspace:      workspace,
		jobQueue:       jobQueue,
		tracker:        tracker,
		logger:         logger,
		configs:        configs,
		pipelineConfig: pipelineConfig,
		agentModels:    agentModels,
		maxRetries:     maxRetries,
	}
}

func (e *Engine) Run(ctx context.Context, j *job.Job, issCtx issue.IssueContext, tools output.ToolProvider) (ports.ExecutionResult, error) {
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
		implDone         bool // Agent explicitly called "done"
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
			if phaseErr == nil {
				// Apply confidence gate after successful ingestion
				phaseErr = e.applyConfidenceGate(ctx, j, issCtx, phaseLogger)
			}

		case job.PhaseExploration:
			explorationNotes, phaseErr = e.runExploration(ctx, phaseLogger, issCtx, j.ComplexityTier, tools)

		case job.PhaseSynthesis:
			problemSummary, phaseErr = e.runSynthesis(ctx, phaseLogger, issCtx, explorationNotes, j.ComplexityTier)

		case job.PhasePlanning:
			solutionPlan, phaseErr = e.runPlanning(ctx, phaseLogger, problemSummary, explorationNotes, j.ComplexityTier)
			if phaseErr == nil && len(solutionPlan.Steps) == 0 {
				phaseLogger.Info("plan has no steps, nothing to implement")
				result.Status = job.StatusCompleted
				return result, nil
			}

		case job.PhaseImplementation:
			var implResult ImplementationResult
			implResult, phaseErr = e.runImplementation(ctx, phaseLogger, solutionPlan, j.ComplexityTier, tools)
			if phaseErr == nil {
				implSummary = implResult.Summary
				implDone = implResult.IsDone
				if implResult.Returned {
					j.SetReturnContext(job.ReturnContext{
						Phase:         job.PhaseImplementation,
						BlockingIssue: implResult.Summary,
					})
					phaseErr = fmt.Errorf("%w: agent returned during implementation: %s",
						ports.ErrIssueReturned, implResult.Summary)
				}
			}

		case job.PhaseVerification:
			// Skip verification if agent explicitly called "done"
			if implDone {
				phaseLogger.Info("skipping verification - agent signaled completion")
				continue
			}
			var vr VerificationResult
			vr, phaseErr = e.runVerification(ctx, phaseLogger, solutionPlan, implSummary, j.ComplexityTier, tools)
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

func (e *Engine) resolveOptsForComplexity(phase job.Phase, complexity job.ComplexityTier) ports.LLMOptions {
	cfg := e.configs[phase]
	effectiveTier := escalateModelTier(cfg.ModelTier, complexity)
	return ports.LLMOptions{
		Model: ResolveModel(effectiveTier, e.agentModels),
	}
}

//
// | Phase Config Tier | SIMPLE | STANDARD | COMPLEX |
// |-------------------|--------|----------|---------|
// | Light             | Light  | Medium   | Medium  |
// | Medium            | Medium | Medium   | Heavy   |
// | Heavy             | Heavy  | Heavy    | Heavy   |
func escalateModelTier(baseTier agent.ModelTier, complexity job.ComplexityTier) agent.ModelTier {
	switch complexity {
	case job.ComplexitySimple:
		return baseTier
	case job.ComplexityStandard:
		if baseTier == agent.TierLight {
			return agent.TierMedium
		}
		return baseTier
	case job.ComplexityComplex:
		if baseTier == agent.TierLight || baseTier == agent.TierMedium {
			return agent.TierHeavy
		}
		return baseTier
	default:
		return baseTier
	}
}

// applyConfidenceGate checks the confidence score from ingestion and decides
// whether to continue, request clarification, or return the issue.
func (e *Engine) applyConfidenceGate(ctx context.Context, j *job.Job, issCtx issue.IssueContext, logger output.Logger) error {
	score := issCtx.ConfidenceScore

	logger.Info("confidence gate evaluation",
		ports.F("score", score),
		ports.F("complexity", string(issCtx.ComplexityTier)),
		ports.F("high_threshold", e.pipelineConfig.ConfidenceHighThreshold),
		ports.F("low_threshold", e.pipelineConfig.ConfidenceLowThreshold),
	)

	j.SetComplexityTier(issCtx.ComplexityTier)

	if score >= e.pipelineConfig.ConfidenceHighThreshold {
		logger.Info("confidence gate passed, continuing")
		return nil
	}

	if score < e.pipelineConfig.ConfidenceLowThreshold {
		j.SetReturnContext(job.ReturnContext{
			Phase:         job.PhaseIngestion,
			BlockingIssue: "Insufficient context to understand the issue",
			Suggestions:   issCtx.ClarificationQuestions,
		})
		return fmt.Errorf("%w: confidence score %d is below threshold %d - insufficient context",
			ports.ErrIssueReturned, score, e.pipelineConfig.ConfidenceLowThreshold)
	}

	if len(issCtx.ClarificationQuestions) > 0 && e.tracker != nil && issCtx.RawIssue != nil {
		if err := e.tracker.RequestClarification(ctx, issCtx.RawIssue.ExternalID, issCtx.ClarificationQuestions); err != nil {
			logger.Warn("failed to request clarification", ports.F("error", err.Error()))
		}
	}

	j.SetReturnContext(job.ReturnContext{
		Phase:         job.PhaseIngestion,
		BlockingIssue: "Issue requires clarification before processing",
		Suggestions:   issCtx.ClarificationQuestions,
	})

	return fmt.Errorf("%w: confidence score %d requires clarification (threshold: %d)",
		ports.ErrIssueReturned, score, e.pipelineConfig.ConfidenceHighThreshold)
}

func (e *Engine) runIngestion(ctx context.Context, logger output.Logger, issCtx issue.IssueContext) (issue.IssueContext, error) {
	if issCtx.RawIssue == nil {
		return issCtx, fmt.Errorf("ingestion: raw issue is nil")
	}
	cfg := e.configs[job.PhaseIngestion]
	runner := NewIngestionRunner(e.llm, logger, cfg, e.resolveOpts(job.PhaseIngestion))
	return runner.Run(ctx, *issCtx.RawIssue)
}

func (e *Engine) runExploration(ctx context.Context, logger output.Logger, issCtx issue.IssueContext, complexity job.ComplexityTier, tools output.ToolProvider) (ExplorationNotes, error) {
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
	runner := NewExplorationRunner(agentRunner, tools, logger, cfg, e.resolveOptsForComplexity(job.PhaseExploration, complexity))
	return runner.Run(ctx, issCtx)
}

func (e *Engine) runSynthesis(ctx context.Context, logger output.Logger, issCtx issue.IssueContext, notes ExplorationNotes, complexity job.ComplexityTier) (ProblemSummary, error) {
	cfg := e.configs[job.PhaseSynthesis]
	runner := NewSynthesisRunner(e.llm, logger, cfg, e.resolveOptsForComplexity(job.PhaseSynthesis, complexity))
	return runner.Run(ctx, issCtx, notes)
}

func (e *Engine) runPlanning(ctx context.Context, logger output.Logger, summary ProblemSummary, notes ExplorationNotes, complexity job.ComplexityTier) (SolutionPlan, error) {
	cfg := e.configs[job.PhasePlanning]
	runner := NewPlanningRunner(e.llm, logger, cfg, e.resolveOptsForComplexity(job.PhasePlanning, complexity))
	return runner.Run(ctx, summary, notes)
}

func (e *Engine) runImplementation(ctx context.Context, logger output.Logger, plan SolutionPlan, complexity job.ComplexityTier, tools output.ToolProvider) (ImplementationResult, error) {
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
	runner := NewImplementationRunner(agentRunner, tools, logger, cfg, e.resolveOptsForComplexity(job.PhaseImplementation, complexity))
	return runner.Run(ctx, plan)
}

func (e *Engine) runVerification(ctx context.Context, logger output.Logger, plan SolutionPlan, implSummary string, complexity job.ComplexityTier, tools output.ToolProvider) (VerificationResult, error) {
	cfg := e.configs[job.PhaseVerification]
	runner := NewVerificationRunner(e.llm, tools, logger, cfg, e.resolveOptsForComplexity(job.PhaseVerification, complexity))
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

func (e *Engine) restoreFromCheckpoint(cp *job.Checkpoint, logger output.Logger) (SolutionPlan, ExplorationNotes, ProblemSummary, string) {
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
