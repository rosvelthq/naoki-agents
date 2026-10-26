package config_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

func TestLoad_DefaultsWithoutOverrides(t *testing.T) {
	t.Setenv("EXTERNALS__GITHUB__PUSH_QUEUE_SIZE", "")
	t.Setenv("PRESENTATION__WORKERS__EVALUATION__WORKERS", "")
	t.Setenv("EXTERNALS__SMTP__PORT", "")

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
	if cfg.Auth.SignupEnabled {
		t.Fatal("Auth.SignupEnabled should default false")
	}
	if cfg.Auth.PasswordLoginEnabled {
		t.Fatal("Auth.PasswordLoginEnabled should default false")
	}
	if cfg.Billing.Enabled {
		t.Fatal("Billing.Enabled should default false")
	}
	if cfg.Billing.DefaultPlanCode != "free" {
		t.Fatalf("Billing.DefaultPlanCode = %q", cfg.Billing.DefaultPlanCode)
	}
}

func TestLoad_FeatureDependencies(t *testing.T) {
	tests := []struct {
		name string
		set  map[string]string
		want string
	}{
		{
			name: "chat requires sessions",
			set:  map[string]string{"INTERNAL__CHAT__ENABLED": "true", "INTERNAL__SESSIONS__ENABLED": "false"},
			want: "INTERNAL:CHAT:ENABLED requires INTERNAL:SESSIONS:ENABLED",
		},
		{
			name: "agentic requires sessions",
			set:  map[string]string{"INTERNAL__AGENTIC__ENABLED": "true", "INTERNAL__SESSIONS__ENABLED": "false"},
			want: "INTERNAL:AGENTIC:ENABLED requires INTERNAL:SESSIONS:ENABLED",
		},
		{
			name: "environments require GitHub App credentials",
			set:  map[string]string{"INTERNAL__POD__DRIVER": "mock", "EXTERNALS__GITHUB__APP__ID": "", "EXTERNALS__GITHUB__PRIVATE_KEY": ""},
			want: "INTERNAL:POD:DRIVER (or INTERNAL:ENVIRONMENT:PROVIDER) requires EXTERNALS:GITHUB:APP:ID and EXTERNALS:GITHUB:PRIVATE_KEY",
		},
		{
			name: "valid dependencies",
			set: map[string]string{
				"INTERNAL__CHAT__ENABLED": "true", "INTERNAL__SESSIONS__ENABLED": "true", "INTERNAL__AGENTIC__ENABLED": "true",
				"INTERNAL__POD__DRIVER": "mock", "EXTERNALS__GITHUB__APP__ID": "1", "EXTERNALS__GITHUB__PRIVATE_KEY": "test-key",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for key, value := range tt.set {
				t.Setenv(key, value)
			}
			_, err := config.Load()
			if tt.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Load() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestLoad_JobsAgenticFromEnv(t *testing.T) {
	const key = "INTERNAL__JOBS__AGENTIC__ENABLED"

	tests := []struct {
		name  string
		value *string
		want  bool
	}{
		{name: "key absent defaults false", want: false},
		{name: "true enables agentic tickets", value: ptr("true"), want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.value == nil {
				prior, wasSet := os.LookupEnv(key)
				if err := os.Unsetenv(key); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if wasSet {
						_ = os.Setenv(key, prior)
						return
					}
					_ = os.Unsetenv(key)
				})
			} else {
				t.Setenv(key, *tt.value)
			}

			cfg, err := config.Load()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Jobs.Agentic != tt.want {
				t.Fatalf("Jobs.Agentic = %v, want %v", cfg.Jobs.Agentic, tt.want)
			}
		})
	}
}

func ptr(s string) *string { return &s }

func TestLoad_BillingEnabledRequiresStripe(t *testing.T) {
	t.Setenv("INTERNAL__BILLING__ENABLED", "true")
	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "EXTERNALS__STRIPE__SECRET_KEY") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_BillingEnabledAcceptsLocalhostHTTP(t *testing.T) {
	t.Setenv("INTERNAL__BILLING__ENABLED", "true")
	t.Setenv("EXTERNALS__STRIPE__SECRET_KEY", "sk_test_x")
	t.Setenv("EXTERNALS__STRIPE__WEBHOOK_SECRET", "whsec_x")
	t.Setenv("INTERNAL__BILLING__CHECKOUT_SUCCESS_URL", "http://localhost:5173/billing/success")
	t.Setenv("INTERNAL__BILLING__CHECKOUT_CANCEL_URL", "http://localhost:5173/billing/cancel")
	t.Setenv("INTERNAL__BILLING__PORTAL_RETURN_URL", "http://localhost:5173/billing")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Billing.Enabled {
		t.Fatal("expected billing enabled")
	}
}

func TestLoad_ExecutionWorkerCapsClamp(t *testing.T) {
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__WORKERS", "2")
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__PER_ORGANIZATION_WORKERS", "5")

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
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__WORKERS", "0")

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
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__WORKERS", "-1")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "PRESENTATION__WORKERS__EXECUTION__WORKERS") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidExecutionPerOrgCount(t *testing.T) {
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__PER_ORGANIZATION_WORKERS", "-1")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "PRESENTATION__WORKERS__EXECUTION__PER_ORGANIZATION_WORKERS") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidEvalWorkers(t *testing.T) {
	t.Setenv("PRESENTATION__WORKERS__EVALUATION__WORKERS", "nope")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "PRESENTATION__WORKERS__EVALUATION__WORKERS") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidGitHubAppID(t *testing.T) {
	t.Setenv("EXTERNALS__GITHUB__APP__ID", "not-a-number")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "EXTERNALS__GITHUB__APP__ID") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidSMTPPort(t *testing.T) {
	t.Setenv("EXTERNALS__SMTP__PORT", "0")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "EXTERNALS__SMTP__PORT") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidExecutionMaxTokens(t *testing.T) {
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__MAX_TOKENS", "-1")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "PRESENTATION__WORKERS__EXECUTION__MAX_TOKENS") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_ExecutionMaxWallClockDefault(t *testing.T) {
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__MAX_WALLCLOCK", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jobs.Execution.MaxWallClock != time.Hour {
		t.Fatalf("MaxWallClock = %s, want 1h", cfg.Jobs.Execution.MaxWallClock)
	}
}

func TestLoad_CodeReviewThresholdDefault(t *testing.T) {
	t.Setenv("PRESENTATION__WORKERS__CODE_REVIEW__THRESHOLD", "")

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
	t.Setenv("PRESENTATION__WORKERS__CODE_REVIEW__ENABLED", "false")
	// An otherwise-invalid worker count must not fail startup when review is off.
	t.Setenv("PRESENTATION__WORKERS__CODE_REVIEW__WORKERS", "0")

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
	t.Setenv("PRESENTATION__WORKERS__CODE_REVIEW__WORKERS", "0")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Jobs.CodeReview.Enabled {
		t.Fatal("CodeReview.Enabled = true, want false when workers = 0")
	}
}

func TestLoad_RejectsNegativeCodeReviewWorkers(t *testing.T) {
	t.Setenv("PRESENTATION__WORKERS__CODE_REVIEW__WORKERS", "-1")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error for negative worker count")
	}
	if !strings.Contains(err.Error(), "PRESENTATION__WORKERS__CODE_REVIEW__WORKERS") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidExecutionMaxWallClock(t *testing.T) {
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__MAX_WALLCLOCK", "nope")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "PRESENTATION__WORKERS__EXECUTION__MAX_WALLCLOCK") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_RejectsInvalidReaperStaleAge(t *testing.T) {
	t.Setenv("INTERNAL__JOBS__REAPER_STALE_AGE", "not-a-duration")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "INTERNAL__JOBS__REAPER_STALE_AGE") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_SessionsCodingBudgetsDefault(t *testing.T) {
	t.Setenv("INTERNAL__SESSIONS__MAX_MINUTES_TIMEOUT", "")
	t.Setenv("INTERNAL__SESSIONS__MAX_MINUTES_LEASE", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Sessions.MaxMinutesTimeout != 60 {
		t.Fatalf("Sessions.MaxMinutesTimeout = %d, want 60", cfg.Sessions.MaxMinutesTimeout)
	}
	if cfg.Sessions.MaxMinutesLease != 65 {
		t.Fatalf("Sessions.MaxMinutesLease = %d, want 65", cfg.Sessions.MaxMinutesLease)
	}
}

func TestLoad_AgenticCodingBudgetsDefault(t *testing.T) {
	t.Setenv("INTERNAL__AGENTIC__MAX_MINUTES_TIMEOUT", "")
	t.Setenv("INTERNAL__AGENTIC__MAX_MINUTES_LEASE", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agentic.MaxMinutesTimeout != 60 {
		t.Fatalf("Agentic.MaxMinutesTimeout = %d, want 60", cfg.Agentic.MaxMinutesTimeout)
	}
	if cfg.Agentic.MaxMinutesLease != 65 {
		t.Fatalf("Agentic.MaxMinutesLease = %d, want 65", cfg.Agentic.MaxMinutesLease)
	}
}

func TestLoad_RejectsSessionsLeaseShorterThanTimeout(t *testing.T) {
	t.Setenv("INTERNAL__SESSIONS__MAX_MINUTES_TIMEOUT", "30")
	t.Setenv("INTERNAL__SESSIONS__MAX_MINUTES_LEASE", "10")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "MAX_MINUTES_LEASE") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoad_ApplicationPortNumeric(t *testing.T) {
	t.Setenv("PRESENTATION__API__PORT", "3001")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Application.Port != ":3001" {
		t.Fatalf("Application.Port = %q", cfg.Application.Port)
	}
}

func TestLoad_JobsEnabledFromEnv(t *testing.T) {
	t.Setenv("INTERNAL__JOBS__ENABLED", "true")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Jobs.Enabled {
		t.Fatal("expected jobs enabled")
	}
}

func TestLoad_JobsDriverDefault(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jobs.Driver != "pgsql" {
		t.Fatalf("Driver = %q, want pgsql", cfg.Jobs.Driver)
	}
}

func TestLoad_JobsDriverFromEnv(t *testing.T) {
	t.Setenv("INTERNAL__JOBS__DRIVER", "Memory")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jobs.Driver != "memory" {
		t.Fatalf("Driver = %q, want memory", cfg.Jobs.Driver)
	}
}

func TestLoad_JobsDriverInvalid(t *testing.T) {
	t.Setenv("INTERNAL__JOBS__DRIVER", "redis")

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "INTERNAL__JOBS__DRIVER") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoad_MicroVMNodeToken(t *testing.T) {
	for _, token := range []string{"", "fake-config-node-token"} {
		t.Setenv("INTERNAL__ENVIRONMENT__MICROVM__NODE_TOKEN", token)
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Environments.MicroVM.NodeToken != token {
			t.Fatal("microVM node token did not load")
		}
	}
}
