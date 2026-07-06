package config

import (
	"fmt"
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

type CodeReviewJobsConfig struct {
	Workers   int
	Model     string
	Threshold int
	AutoMerge bool
}

type NaokifileEvalJobsConfig struct {
	Model string
}

func loadJobs() (JobsConfig, error) {
	defaultModel := env.GetString("INTERNAL:LLM:DEFAULT_MODEL").Default("")
	evalModel := env.GetString("PRESENTATION:WORKERS:EVALUATION:MODEL").Default("")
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
		Enabled:        env.GetBool("INTERNAL:JOBS:ENABLED").Default(false),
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
	workers, err := env.GetInt("PRESENTATION:WORKERS:EVALUATION:WORKERS").PositiveDefault(3)
	if err != nil {
		return EvalJobsConfig{}, err
	}
	return EvalJobsConfig{
		Model:   model,
		Image:   env.GetString("PRESENTATION:WORKERS:EVALUATION:IMAGE").Default(""),
		Workers: workers,
	}, nil
}

func loadDecompositionJobs() (DecompositionJobsConfig, error) {
	workers, err := env.GetInt("PRESENTATION:WORKERS:DECOMPOSITION:WORKERS").PositiveDefault(1)
	if err != nil {
		return DecompositionJobsConfig{}, err
	}
	return DecompositionJobsConfig{
		Model:   env.GetString("PRESENTATION:WORKERS:DECOMPOSITION:MODEL").Default(""),
		Workers: workers,
	}, nil
}

func loadExecutionJobs() (ExecutionJobsConfig, error) {
	total, err := env.GetInt("PRESENTATION:WORKERS:EXECUTION:WORKERS").NonNegativeDefault(1)
	if err != nil {
		return ExecutionJobsConfig{}, err
	}
	perOrg, err := env.GetInt("PRESENTATION:WORKERS:EXECUTION:PER_ORGANIZATION_WORKERS").NonNegativeDefault(1)
	if err != nil {
		return ExecutionJobsConfig{}, err
	}
	if perOrg > total {
		perOrg = total
	}
	maxTokens, err := env.GetInt("PRESENTATION:WORKERS:EXECUTION:MAX_TOKENS").PositiveDefault(10_000_000)
	if err != nil {
		return ExecutionJobsConfig{}, err
	}
	maxIter, err := env.GetInt("PRESENTATION:WORKERS:EXECUTION:MAX_ITERATIONS").PositiveDefault(200)
	if err != nil {
		return ExecutionJobsConfig{}, err
	}
	maxWallClock, err := loadExecutionMaxWallClock()
	if err != nil {
		return ExecutionJobsConfig{}, err
	}
	return ExecutionJobsConfig{
		Model:                env.GetString("PRESENTATION:WORKERS:EXECUTION:MODEL").Default(""),
		TotalCount:           total,
		PerOrganizationCount: perOrg,
		MaxTokens:            maxTokens,
		MaxIterations:        maxIter,
		MaxWallClock:         maxWallClock,
	}, nil
}

func loadExecutionMaxWallClock() (time.Duration, error) {
	raw := env.GetString("PRESENTATION:WORKERS:EXECUTION:MAX_WALLCLOCK").Default("30m")
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s: invalid duration %q", env.ResolveKey("PRESENTATION:WORKERS:EXECUTION:MAX_WALLCLOCK"), raw)
	}
	return d, nil
}

func loadCodeReviewJobs() (CodeReviewJobsConfig, error) {
	workers, err := env.GetInt("PRESENTATION:WORKERS:CODE_REVIEW:WORKERS").PositiveDefault(2)
	if err != nil {
		return CodeReviewJobsConfig{}, err
	}
	threshold, err := env.GetInt("PRESENTATION:WORKERS:CODE_REVIEW:THRESHOLD").PositiveDefault(70)
	if err != nil {
		return CodeReviewJobsConfig{}, err
	}
	return CodeReviewJobsConfig{
		Workers:   workers,
		Model:     env.GetString("PRESENTATION:WORKERS:CODE_REVIEW:MODEL").Default(""),
		Threshold: threshold,
		AutoMerge: env.GetBool("PRESENTATION:WORKERS:CODE_REVIEW:AUTO_MERGE").Default(false),
	}, nil
}

func loadNaokifileEvalJobs() (NaokifileEvalJobsConfig, error) {
	return NaokifileEvalJobsConfig{
		Model: env.GetString("PRESENTATION:WORKERS:NAOKIFILE_EVAL:MODEL").Default(""),
	}, nil
}

func loadReaperStaleAge() (time.Duration, error) {
	raw := env.GetString("INTERNAL:JOBS:REAPER_STALE_AGE").Default("1h")
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s: invalid duration %q", env.ResolveKey("INTERNAL:JOBS:REAPER_STALE_AGE"), raw)
	}
	return d, nil
}
