package config_test

import (
	"strings"
	"testing"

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
	if cfg.SMTP.Port != 587 {
		t.Fatalf("SMTP.Port = %d", cfg.SMTP.Port)
	}
	if cfg.Application.Port != ":8080" && !strings.Contains(cfg.Application.Port, "8080") {
		t.Fatalf("Application.Port = %q", cfg.Application.Port)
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
