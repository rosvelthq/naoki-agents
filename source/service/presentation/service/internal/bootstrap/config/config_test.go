package config_test

import (
	"strings"
	"testing"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

func TestLoad_DefaultsWithoutOverrides(t *testing.T) {
	t.Setenv("NAOKI_GITHUB_PUSH_QUEUE_SIZE", "")
	t.Setenv("NAOKI_EVAL_WORKERS", "")
	t.Setenv("SMTP_PORT", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GitHub.PushQueueSize != 64 {
		t.Fatalf("PushQueueSize = %d", cfg.GitHub.PushQueueSize)
	}
	if cfg.Jobs.Eval.Workers != 3 {
		t.Fatalf("Eval.Workers = %d", cfg.Jobs.Eval.Workers)
	}
	if cfg.Jobs.Execution.TotalCount != 1 {
		t.Fatalf("Execution.TotalCount = %d", cfg.Jobs.Execution.TotalCount)
	}
	if cfg.Jobs.Execution.PerOrganizationCount != 1 {
		t.Fatalf("Execution.PerOrganizationCount = %d", cfg.Jobs.Execution.PerOrganizationCount)
	}
	if cfg.SMTP.Port != 587 {
		t.Fatalf("SMTP.Port = %d", cfg.SMTP.Port)
	}
	if cfg.Application.Port != ":8080" && !strings.Contains(cfg.Application.Port, "8080") {
		t.Fatalf("Application.Port = %q", cfg.Application.Port)
	}
}

func TestLoad_ExecutionWorkerCapsClamp(t *testing.T) {
	t.Setenv("WORKERS__EXECUTION__TOTAL_COUNT", "2")
	t.Setenv("WORKERS__EXECUTION__PER_ORGANIZATION_COUNT", "5")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jobs.Execution.TotalCount != 2 {
		t.Fatalf("TotalCount = %d, want 2", cfg.Jobs.Execution.TotalCount)
	}
	if cfg.Jobs.Execution.PerOrganizationCount != 2 {
		t.Fatalf("PerOrganizationCount = %d, want 2 (clamped)", cfg.Jobs.Execution.PerOrganizationCount)
	}
}

func TestLoad_AllowsZeroExecutionTotalCount(t *testing.T) {
	t.Setenv("WORKERS__EXECUTION__TOTAL_COUNT", "0")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jobs.Execution.TotalCount != 0 {
		t.Fatalf("TotalCount = %d, want 0", cfg.Jobs.Execution.TotalCount)
	}
	if cfg.Jobs.Execution.PerOrganizationCount != 0 {
		t.Fatalf("PerOrganizationCount = %d, want 0 (clamped to total)", cfg.Jobs.Execution.PerOrganizationCount)
	}
}

func TestLoad_RejectsNegativeExecutionTotalCount(t *testing.T) {
	t.Setenv("WORKERS__EXECUTION__TOTAL_COUNT", "-1")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "WORKERS__EXECUTION__TOTAL_COUNT") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidExecutionPerOrgCount(t *testing.T) {
	t.Setenv("WORKERS__EXECUTION__PER_ORGANIZATION_COUNT", "-1")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "WORKERS__EXECUTION__PER_ORGANIZATION_COUNT") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidEvalWorkers(t *testing.T) {
	t.Setenv("NAOKI_EVAL_WORKERS", "nope")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "NAOKI_EVAL_WORKERS") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidGitHubAppID(t *testing.T) {
	t.Setenv("GITHUB_APP_ID", "not-a-number")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "GITHUB_APP_ID") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidSMTPPort(t *testing.T) {
	t.Setenv("SMTP_PORT", "0")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "SMTP_PORT") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidExecutionMaxTokens(t *testing.T) {
	t.Setenv("NAOKI_EXECUTION_MAX_TOKENS", "-1")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "NAOKI_EXECUTION_MAX_TOKENS") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_ExecutionMaxWallClockDefault(t *testing.T) {
	t.Setenv("NAOKI_EXECUTION_MAX_WALLCLOCK", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jobs.Execution.MaxWallClock != 30*time.Minute {
		t.Fatalf("MaxWallClock = %s, want 30m", cfg.Jobs.Execution.MaxWallClock)
	}
}

func TestLoad_CodeReviewThresholdDefault(t *testing.T) {
	t.Setenv("NAOKI_CODE_REVIEW_THRESHOLD", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jobs.CodeReview.Threshold != 70 {
		t.Fatalf("CodeReview.Threshold = %d, want 70", cfg.Jobs.CodeReview.Threshold)
	}
}

func TestLoad_CodeReviewEnabledDefault(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Jobs.CodeReview.Enabled {
		t.Fatal("CodeReview.Enabled = false, want true by default")
	}
}

func TestLoad_CodeReviewDisabled_IgnoresWorkers(t *testing.T) {
	t.Setenv("WORKERS__CODE_REVIEW__ENABLED", "false")
	// An otherwise-invalid worker count must not fail startup when review is off.
	t.Setenv("NAOKI_CODE_REVIEW_WORKERS", "0")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Jobs.CodeReview.Enabled {
		t.Fatal("CodeReview.Enabled = true, want false")
	}
	if cfg.Jobs.CodeReview.AutoMerge {
		t.Fatal("CodeReview.AutoMerge = true, want false when disabled")
	}
}

func TestLoad_CodeReviewZeroWorkersDisables(t *testing.T) {
	t.Setenv("NAOKI_CODE_REVIEW_WORKERS", "0")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Jobs.CodeReview.Enabled {
		t.Fatal("CodeReview.Enabled = true, want false when workers = 0")
	}
}

func TestLoad_RejectsNegativeCodeReviewWorkers(t *testing.T) {
	t.Setenv("NAOKI_CODE_REVIEW_WORKERS", "-1")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error for negative worker count")
	}
	if !strings.Contains(err.Error(), "NAOKI_CODE_REVIEW_WORKERS") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidExecutionMaxWallClock(t *testing.T) {
	t.Setenv("NAOKI_EXECUTION_MAX_WALLCLOCK", "nope")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "NAOKI_EXECUTION_MAX_WALLCLOCK") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidReaperStaleAge(t *testing.T) {
	t.Setenv("NAOKI_REAPER_STALE_AGE", "not-a-duration")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "NAOKI_REAPER_STALE_AGE") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_ApplicationPortNumeric(t *testing.T) {
	t.Setenv("PRESENTATION_PORT", "3001")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Application.Port != ":3001" {
		t.Fatalf("Application.Port = %q", cfg.Application.Port)
	}
}

func TestLoad_JobsEnabledFromEnv(t *testing.T) {
	t.Setenv("NAOKI_JOBS_ENABLED", "true")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Jobs.Enabled {
		t.Fatal("expected jobs enabled")
	}
}
