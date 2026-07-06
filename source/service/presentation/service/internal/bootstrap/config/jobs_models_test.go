package config_test

import (
	"testing"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

func TestJobsConfig_ModelFor_PerJobAndDefault(t *testing.T) {
	t.Setenv("INTERNAL__LLM__DEFAULT_MODEL", "deepseek-chat")
	t.Setenv("PRESENTATION__WORKERS__EVALUATION__MODEL", "gpt-4o")
	t.Setenv("PRESENTATION__WORKERS__DECOMPOSITION__MODEL", "")
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__MODEL", "claude-sonnet-4-6")
	t.Setenv("PRESENTATION__WORKERS__CODE_REVIEW__MODEL", "")
	t.Setenv("PRESENTATION__WORKERS__NAOKIFILE_EVAL__MODEL", "gemini-2.0-flash")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}

	if got := cfg.Jobs.ModelFor(job.KindEvaluation); got != "gpt-4o" {
		t.Fatalf("evaluation = %q", got)
	}
	if got := cfg.Jobs.ModelFor(job.KindDecomposition); got != "deepseek-chat" {
		t.Fatalf("decomposition = %q", got)
	}
	if got := cfg.Jobs.ModelFor(job.KindExecution); got != "claude-sonnet-4-6" {
		t.Fatalf("execution = %q", got)
	}
	if got := cfg.Jobs.ModelFor(job.KindNaokifileEvaluation); got != "gemini-2.0-flash" {
		t.Fatalf("naokifile = %q", got)
	}
}

func TestJobsConfig_ModelFor_EvalModelAsDefault(t *testing.T) {
	t.Setenv("INTERNAL__LLM__DEFAULT_MODEL", "")
	t.Setenv("PRESENTATION__WORKERS__EVALUATION__MODEL", "deepseek-chat")
	t.Setenv("PRESENTATION__WORKERS__DECOMPOSITION__MODEL", "")
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__MODEL", "")
	t.Setenv("PRESENTATION__WORKERS__CODE_REVIEW__MODEL", "")
	t.Setenv("PRESENTATION__WORKERS__NAOKIFILE_EVAL__MODEL", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Jobs.ModelFor(job.KindDecomposition); got != "deepseek-chat" {
		t.Fatalf("eval model fallback = %q", got)
	}
}
