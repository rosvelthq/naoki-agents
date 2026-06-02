package config_test

import (
	"testing"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

func TestJobsConfig_ModelFor_PerJobAndDefault(t *testing.T) {
	t.Setenv("NAOKI_LLM_DEFAULT_MODEL", "deepseek-chat")
	t.Setenv("NAOKI_EVAL_MODEL", "gpt-4o")
	t.Setenv("NAOKI_DECOMPOSITION_MODEL", "")
	t.Setenv("NAOKI_EXECUTION_MODEL", "claude-sonnet-4-6")
	t.Setenv("NAOKI_CODE_REVIEW_MODEL", "")
	t.Setenv("NAOKI_NAOKIFILE_EVAL_MODEL", "gemini-2.0-flash")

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

func TestJobsConfig_ModelFor_LegacyEvalModelAsDefault(t *testing.T) {
	t.Setenv("NAOKI_LLM_DEFAULT_MODEL", "")
	t.Setenv("NAOKI_EVAL_MODEL", "deepseek-chat")
	t.Setenv("NAOKI_DECOMPOSITION_MODEL", "")
	t.Setenv("NAOKI_EXECUTION_MODEL", "")
	t.Setenv("NAOKI_CODE_REVIEW_MODEL", "")
	t.Setenv("NAOKI_NAOKIFILE_EVAL_MODEL", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Jobs.ModelFor(job.KindDecomposition); got != "deepseek-chat" {
		t.Fatalf("legacy fallback = %q", got)
	}
}
