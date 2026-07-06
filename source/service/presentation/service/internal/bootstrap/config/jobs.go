package config

import (
	"fmt"
	"log"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type JobsConfig struct {
	Enabled        bool
	DefaultModel   string
	Eval           EvalJobsConfig
	Decomposition  DecompositionJobsConfig
	Execution      ExecutionJobsConfig
	CodeReview     CodeReviewJobsConfig
	NaokifileEval  NaokifileEvalJobsConfig
	ReaperStaleAge time.Duration
}

type EvalJobsConfig struct {
	Model   string
	Image   string
	Workers int
}

type DecompositionJobsConfig struct {
	Model   string
	Workers int
}

type ExecutionJobsConfig struct {
	Model                string
	TotalCount           int
	PerOrganizationCount int
	MaxTokens            int
	MaxIterations        int
	MaxWallClock         time.Duration
}

// CodeReviewJobsConfig controls the three code-review modes for tickets that
// reach IN_REVIEW after their PRs are opened:
//
//	Enabled=true,  AutoMerge=true  -> review the PR and auto-merge on approval.
//	Enabled=true,  AutoMerge=false -> review the PR but stay IN_REVIEW awaiting
//	                                  manual approval/merge.
//	Enabled=false                  -> no automated review; the ticket stays
//	                                  IN_REVIEW awaiting manual accept.
type CodeReviewJobsConfig struct {
	Enabled   bool
	Workers   int
	Model     string
	Threshold int
	AutoMerge bool
}

type NaokifileEvalJobsConfig struct {
	Model string
}

func loadJobs() (JobsConfig, error) {
	defaultModel := env.GetString("NAOKI_LLM_DEFAULT_MODEL").Default("")
	evalModel := env.GetString("NAOKI_EVAL_MODEL").Default("")
	if defaultModel == "" {
		defaultModel = evalModel
	}

	eval, err := loadEvalJobs(evalModel)
	if err != nil {
		return JobsConfig{}, err
	}
	decomp, err := loadDecompositionJobs()
	if err != nil {
		return JobsConfig{}, err
	}
	exec, err := loadExecutionJobs()
	if err != nil {
		return JobsConfig{}, err
	}
	cr, err := loadCodeReviewJobs()
	if err != nil {
		return JobsConfig{}, err
	}
	naoki, err := loadNaokifileEvalJobs()
	if err != nil {
		return JobsConfig{}, err
	}
	reaperStale, err := loadReaperStaleAge()
	if err != nil {
		return JobsConfig{}, err
	}
	return JobsConfig{
		Enabled:        env.GetBool("NAOKI_JOBS_ENABLED").Default(false),
		DefaultModel:   defaultModel,
		Eval:           eval,
		Decomposition:  decomp,
		Execution:      exec,
		CodeReview:     cr,
		NaokifileEval:  naoki,
		ReaperStaleAge: reaperStale,
	}, nil
}

func loadEvalJobs(model string) (EvalJobsConfig, error) {
	workers, err := env.GetInt("NAOKI_EVAL_WORKERS").PositiveDefault(3)
	if err != nil {
		return EvalJobsConfig{}, err
	}
	return EvalJobsConfig{
		Model:   model,
		Image:   env.GetString("NAOKI_EVAL_IMAGE").Default(""),
		Workers: workers,
	}, nil
}

func loadDecompositionJobs() (DecompositionJobsConfig, error) {
	workers, err := env.GetInt("NAOKI_DECOMPOSITION_WORKERS").PositiveDefault(1)
	if err != nil {
		return DecompositionJobsConfig{}, err
	}
	return DecompositionJobsConfig{
		Model:   env.GetString("NAOKI_DECOMPOSITION_MODEL").Default(""),
		Workers: workers,
	}, nil
}

func loadExecutionJobs() (ExecutionJobsConfig, error) {
	total, err := env.GetInt("WORKERS__EXECUTION__TOTAL_COUNT").NonNegativeDefault(1)
	if err != nil {
		return ExecutionJobsConfig{}, err
	}
	perOrg, err := env.GetInt("WORKERS__EXECUTION__PER_ORGANIZATION_COUNT").NonNegativeDefault(1)
	if err != nil {
		return ExecutionJobsConfig{}, err
	}
	if perOrg > total {
		perOrg = total
	}
	maxTokens, err := env.GetInt("NAOKI_EXECUTION_MAX_TOKENS").PositiveDefault(10_000_000)
	if err != nil {
		return ExecutionJobsConfig{}, err
	}
	maxIter, err := env.GetInt("NAOKI_EXECUTION_MAX_ITERATIONS").PositiveDefault(200)
	if err != nil {
		return ExecutionJobsConfig{}, err
	}
	maxWallClock, err := loadExecutionMaxWallClock()
	if err != nil {
		return ExecutionJobsConfig{}, err
	}
	return ExecutionJobsConfig{
		Model:                env.GetString("NAOKI_EXECUTION_MODEL").Default(""),
		TotalCount:           total,
		PerOrganizationCount: perOrg,
		MaxTokens:            maxTokens,
		MaxIterations:        maxIter,
		MaxWallClock:         maxWallClock,
	}, nil
}

// loadExecutionMaxWallClock caps a single ticket execution attempt. The loop
// fires escalating soft-landing nudges before this so the agent commits and ends
// cleanly; the hard cap is the safety net.
func loadExecutionMaxWallClock() (time.Duration, error) {
	raw := env.GetString("NAOKI_EXECUTION_MAX_WALLCLOCK").Default("30m")
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("NAOKI_EXECUTION_MAX_WALLCLOCK: invalid duration %q", raw)
	}
	return d, nil
}

func loadCodeReviewJobs() (CodeReviewJobsConfig, error) {
	// Review can be disabled two equivalent ways, neither of which fails startup:
	//   WORKERS__CODE_REVIEW__ENABLED=false, or
	//   NAOKI_CODE_REVIEW_WORKERS=0 (0 workers => nothing to review).
	enabled := env.GetBool("WORKERS__CODE_REVIEW__ENABLED").Default(true)

	workers, err := env.GetInt("NAOKI_CODE_REVIEW_WORKERS").NonNegativeDefault(2)
	if err != nil {
		return CodeReviewJobsConfig{}, err
	}
	if workers == 0 {
		enabled = false
	}
	if !enabled {
		// No workers spawn and no CODE_REVIEW jobs are enqueued; PRs are opened
		// and the ticket stays IN_REVIEW for manual accept.
		return CodeReviewJobsConfig{
			Enabled:   false,
			Model:     env.GetString("NAOKI_CODE_REVIEW_MODEL").Default(""),
			AutoMerge: false,
		}, nil
	}

	threshold, err := env.GetInt("NAOKI_CODE_REVIEW_THRESHOLD").PositiveDefault(70)
	if err != nil {
		return CodeReviewJobsConfig{}, err
	}
	return CodeReviewJobsConfig{
		Enabled:   true,
		Workers:   workers,
		Model:     env.GetString("NAOKI_CODE_REVIEW_MODEL").Default(""),
		Threshold: threshold,
		AutoMerge: loadCodeReviewAutoMerge(),
	}, nil
}

func loadCodeReviewAutoMerge() bool {
	autoMerge := env.GetBool("WORKERS__CODE_REVIEW__AUTO_MERGE")
	if autoMerge.Value() != nil {
		return autoMerge.Default(false)
	}
	legacy := env.GetBool("NAOKI_CODE_REVIEW_AUTO_MERGE")
	if legacy.Value() != nil {
		log.Printf("deprecated: NAOKI_CODE_REVIEW_AUTO_MERGE is deprecated; use WORKERS__CODE_REVIEW__AUTO_MERGE")
		return legacy.Default(false)
	}
	return false
}

func loadNaokifileEvalJobs() (NaokifileEvalJobsConfig, error) {
	return NaokifileEvalJobsConfig{
		Model: env.GetString("NAOKI_NAOKIFILE_EVAL_MODEL").Default(""),
	}, nil
}

func loadReaperStaleAge() (time.Duration, error) {
	raw := env.GetString("NAOKI_REAPER_STALE_AGE").Default("1h")
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("NAOKI_REAPER_STALE_AGE: invalid duration %q", raw)
	}
	return d, nil
}
